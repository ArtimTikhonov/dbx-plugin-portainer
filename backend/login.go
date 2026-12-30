package main

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"

	dbxpluginsdk "github.com/t8y2/dbx/plugins/sdk/go/dbx-plugin-sdk"
)

// readLoginInput keeps the password in the DBX secret binding; it must not be
// accepted from external_config. Preserve whitespace in passwords verbatim.
func readLoginInput(values map[string]any, structured bool) (mode, username, password string, pluginError *dbxpluginsdk.PluginError) {
	mode = "api_token"
	var config, secrets map[string]any
	if structured {
		connection, _ := values["connection"].(map[string]any)
		config, _ = connection["external_config"].(map[string]any)
		secrets, _ = connection["connection_secrets"].(map[string]any)
	} else {
		// Older DBX hosts may provide a flat form. New password mode still
		// requires an explicit secret envelope, never a plain config password.
		config = values
		secrets, _ = values["connection_secrets"].(map[string]any)
	}
	if raw, exists := config["auth_mode"]; exists && raw != nil {
		value, ok := raw.(string)
		if !ok {
			return "", "", "", dbxpluginsdk.NewError(-32602, "Invalid Portainer authentication mode")
		}
		if value != "" {
			mode = value
		}
	}
	switch mode {
	case "api_token":
		return mode, "", "", nil
	case "password":
		username, _ = config["login_username"].(string)
		username = strings.TrimSpace(username)
		password, _ = secrets["login_password"].(string)
		if username == "" || password == "" {
			return "", "", "", dbxpluginsdk.NewError(-32602, "Portainer username and password are required")
		}
		return mode, username, password, nil
	default:
		return "", "", "", dbxpluginsdk.NewError(-32602, "Invalid Portainer authentication mode")
	}
}

// credential serializes authentication and refresh. A failed GET can request
// a new JWT once, without repeating the login if another request refreshed it.
func (s *session) credential(ctx context.Context, rejected string) (string, *dbxpluginsdk.PluginError) {
	s.authMu.Lock()
	defer s.authMu.Unlock()
	if s.loginUsername == "" {
		return s.token, nil
	}
	if s.token != "" && s.token != rejected {
		return s.token, nil
	}
	// The existing DBX TLS setting is respected. Do not send a reusable
	// account password over unencrypted HTTP except to an explicit loopback
	// endpoint (for local testing or an established DBX tunnel).
	parsed, err := url.Parse(s.baseURL)
	if err != nil {
		return "", dbxpluginsdk.NewError(-32000, "Invalid Portainer URL")
	}
	host := parsed.Hostname()
	if parsed.Scheme != "https" && !(parsed.Scheme == "http" && (host == "localhost" || host == "127.0.0.1" || host == "::1")) {
		return "", dbxpluginsdk.NewError(-32000, "Username/password login requires HTTPS (or a local tunnel endpoint)")
	}
	payload, err := json.Marshal(struct {
		Username string `json:"Username"`
		Password string `json:"Password"`
	}{s.loginUsername, s.loginPassword})
	if err != nil {
		return "", dbxpluginsdk.NewError(-32000, "Could not encode Portainer authentication request")
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, s.baseURL+"/api/auth", bytes.NewReader(payload))
	if err != nil {
		return "", dbxpluginsdk.NewError(-32000, "Could not create Portainer authentication request")
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Accept", "application/json")
	resp, err := s.client.Do(req)
	if err != nil {
		return "", safeTransportError(ctx, err, "Portainer authentication")
	}
	defer resp.Body.Close()
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return "", dbxpluginsdk.NewError(-32000, fmt.Sprintf("Portainer login failed (HTTP %d); check username/password and permissions", resp.StatusCode))
	}
	var reply struct {
		JWT string `json:"jwt"`
	}
	if err := json.NewDecoder(io.LimitReader(resp.Body, 1<<20)).Decode(&reply); err != nil || !looksLikeJWT(reply.JWT) {
		if ctx.Err() != nil {
			return "", safeTransportError(ctx, ctx.Err(), "Portainer authentication response")
		}
		return "", dbxpluginsdk.NewError(-32000, "Portainer login did not return a valid JWT")
	}
	s.token = reply.JWT
	return s.token, nil
}

// getWithStatus exposes status only to support the legacy status route.
// It does not log response bodies, since a remote error can echo secrets.
func (s *session) getWithStatus(path string, query url.Values) ([]byte, int, *dbxpluginsdk.PluginError) {
	return s.getWithNode(path, query, "")
}

func (s *session) getWithNode(path string, query url.Values, node string) ([]byte, int, *dbxpluginsdk.PluginError) {
	return s.getWithNodeContext(context.Background(), path, query, node)
}

func (s *session) getWithNodeContext(ctx context.Context, path string, query url.Values, node string) ([]byte, int, *dbxpluginsdk.PluginError) {
	token, pluginError := s.credential(ctx, "")
	if pluginError != nil {
		return nil, 0, pluginError
	}
	for attempt := 0; attempt < 2; attempt++ {
		body, status, requestErr := s.requestGet(ctx, path, query, token, node)
		if status != http.StatusUnauthorized || s.loginUsername == "" || attempt != 0 {
			return body, status, requestErr
		}
		token, pluginError = s.credential(ctx, token)
		if pluginError != nil {
			return nil, status, pluginError
		}
	}
	return nil, 0, dbxpluginsdk.NewError(-32000, "Portainer authentication failed")
}

func (s *session) requestGet(ctx context.Context, path string, query url.Values, token, node string) ([]byte, int, *dbxpluginsdk.PluginError) {
	endpoint := s.baseURL + path
	if len(query) > 0 {
		endpoint += "?" + query.Encode()
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, endpoint, nil)
	if err != nil {
		return nil, 0, dbxpluginsdk.NewError(-32000, "Failed to build Portainer request")
	}
	if s.loginUsername != "" || looksLikeJWT(token) {
		req.Header.Set("Authorization", "Bearer "+token)
	} else {
		req.Header.Set("X-API-Key", token)
	}
	req.Header.Set("Accept", "application/json")
	if node != "" {
		req.Header.Set(portainerAgentTargetHeader, node)
	}
	resp, err := s.client.Do(req)
	if err != nil {
		return nil, 0, safeTransportError(ctx, err, "Portainer API request")
	}
	defer resp.Body.Close()
	status := resp.StatusCode
	if status < 200 || status >= 300 {
		return nil, status, dbxpluginsdk.NewError(-32000, fmt.Sprintf("Portainer returned HTTP %d", status))
	}
	body, err := io.ReadAll(io.LimitReader(resp.Body, maxResponseBody))
	if err != nil {
		return nil, status, safeTransportError(ctx, err, "Portainer API response")
	}
	return body, status, nil
}
