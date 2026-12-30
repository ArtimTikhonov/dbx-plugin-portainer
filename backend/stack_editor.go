package main

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"

	dbxpluginsdk "github.com/t8y2/dbx/plugins/sdk/go/dbx-plugin-sdk"
)

const maxStackYAMLBytes = 1 << 20

type editableStack struct {
	ID         int             `json:"Id"`
	Name       string          `json:"Name"`
	EndpointID int             `json:"EndpointId"`
	Type       int             `json:"Type"`
	Env        json.RawMessage `json:"Env"`
	GitConfig  json.RawMessage `json:"GitConfig"`
}

type stackFile struct {
	Content string `json:"StackFileContent"`
}

func stackRevision(content string) string {
	sum := sha256.Sum256([]byte(content))
	return hex.EncodeToString(sum[:])
}

func validateStackYAML(content string) *dbxpluginsdk.PluginError {
	if strings.TrimSpace(content) == "" || len(content) > maxStackYAMLBytes || strings.ContainsRune(content, 0) {
		return dbxpluginsdk.NewError(-32602, "Stack YAML is empty, too large (maximum 1 MiB), or contains invalid characters")
	}
	return nil
}

// Read server-authorized metadata and the original stack file. Environment
// values remain in the sidecar only and are never sent in the UI response.
func (s *session) readEditableStack(endpointID, stackID int) (editableStack, string, *dbxpluginsdk.PluginError) {
	var stack editableStack
	if endpointID <= 0 || stackID <= 0 {
		return stack, "", dbxpluginsdk.NewError(-32602, "Missing endpointId or stackId")
	}
	parsed, err := url.Parse(s.baseURL)
	if err != nil || parsed.Scheme != "https" {
		return stack, "", dbxpluginsdk.NewError(-32000, "Stack YAML may contain secrets. HTTPS is required.")
	}
	if !s.tlsVerified && !s.allowUnverifiedStackTLS {
		return stack, "", dbxpluginsdk.NewError(-32000, "Stack YAML requires verified TLS by default. For an isolated test server, explicitly enable Allow unverified TLS for Stack Editor in connection settings and reconnect.")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 8*time.Second)
	defer cancel()
	read := func(path string, dest any) *dbxpluginsdk.PluginError {
		body, _, err := s.getWithNodeContext(ctx, path, nil, "")
		if err != nil { return err }
		if json.Unmarshal(body, dest) != nil { return dbxpluginsdk.NewError(-32000, "Unexpected stack API response") }
		return nil
	}
	path := fmt.Sprintf("/api/stacks/%d", stackID)
	if err := read(path, &stack); err != nil {
		return stack, "", err
	}
	if stack.ID != stackID || stack.EndpointID != endpointID || (stack.Type != 1 && stack.Type != 2) {
		return stack, "", dbxpluginsdk.NewError(-32602, "Stack does not belong to the selected environment or is not a managed Docker stack")
	}
	var file stackFile
	if err := read(path+"/file", &file); err != nil {
		return stack, "", err
	}
	if err := validateStackYAML(file.Content); err != nil {
		return stack, "", err
	}
	return stack, file.Content, nil
}

func canUpdateStack(stack editableStack) bool {
	git := strings.TrimSpace(string(stack.GitConfig))
	// Do not write Git-managed stacks, and never risk replacing an unknown
	// Env field with an empty array.
	env := strings.TrimSpace(string(stack.Env))
	return (strings.HasPrefix(env, "[") || env == "null") && (git == "" || git == "null")
}

func (p *plugin) handleStackFile(values map[string]any) (any, *dbxpluginsdk.PluginError) {
	target, err := p.pickSession(values)
	if err != nil {
		return nil, err
	}
	stack, yaml, err := target.readEditableStack(toInt(values["endpointId"]), toInt(values["stackId"]))
	if err != nil {
		return nil, err
	}
	return map[string]any{"stackId": stack.ID, "name": stack.Name, "yaml": yaml, "revision": stackRevision(yaml),
		"tlsVerified": target.tlsVerified, "canUpdate": target.allowStackUpdate && canUpdateStack(stack)}, nil
}

// handleStackUpdate is intentionally not registered as an MCP tool. The
// workbench requires a per-connection opt-in, backup acknowledgement, typed
// stack name and original revision, then sends one explicit update request.
func (p *plugin) handleStackUpdate(values map[string]any) (any, *dbxpluginsdk.PluginError) {
	target, err := p.pickSession(values)
	if err != nil {
		return nil, err
	}
	if !target.allowStackUpdate {
		return nil, dbxpluginsdk.NewError(-32000, "Stack updates are disabled for this connection")
	}
	content, ok := values["yaml"].(string)
	if !ok {
		return nil, dbxpluginsdk.NewError(-32602, "Missing stack YAML")
	}
	if err := validateStackYAML(content); err != nil {
		return nil, err
	}
	endpointID, stackID := toInt(values["endpointId"]), toInt(values["stackId"])
	if !toBool(values["backupConfirmed"]) || toStr(values["confirmName"]) == "" || toStr(values["revision"]) == "" {
		return nil, dbxpluginsdk.NewError(-32602, "Backup acknowledgement, original revision and typed stack name are required")
	}
	target.stackWriteMu.Lock()
	defer target.stackWriteMu.Unlock()
	stack, original, err := target.readEditableStack(endpointID, stackID)
	if err != nil {
		return nil, err
	}
	if !canUpdateStack(stack) {
		return nil, dbxpluginsdk.NewError(-32000, "Git-managed stacks or stacks without environment metadata cannot be updated here")
	}
	if toStr(values["confirmName"]) != stack.Name || toStr(values["revision"]) != stackRevision(original) {
		return nil, dbxpluginsdk.NewError(-32000, "Stack name or original revision changed; reload before updating")
	}
	if content == original {
		return nil, dbxpluginsdk.NewError(-32602, "No changes to deploy")
	}
	// Preserve the current server-side environment variables, never ask the
	// workbench to read/edit them. No prune or extra operations.
	payload, marshalError := json.Marshal(struct {
		StackFileContent string          `json:"StackFileContent"`
		Env              json.RawMessage `json:"Env"`
		Prune            bool            `json:"Prune"`
	}{content, stack.Env, false})
	if marshalError != nil {
		return nil, dbxpluginsdk.NewError(-32000, "Could not encode stack update")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 45*time.Second)
	defer cancel()
	token, err := target.credential(ctx, "")
	if err != nil {
		return nil, err
	}
	query := url.Values{"endpointId": {strconv.Itoa(endpointID)}}
	req, requestError := http.NewRequestWithContext(ctx, http.MethodPut, target.baseURL+fmt.Sprintf("/api/stacks/%d?", stackID)+query.Encode(), bytes.NewReader(payload))
	if requestError != nil {
		return nil, dbxpluginsdk.NewError(-32000, "Could not build stack update request")
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Accept", "application/json")
	if target.loginUsername != "" || looksLikeJWT(token) {
		req.Header.Set("Authorization", "Bearer "+token)
	} else {
		req.Header.Set("X-API-Key", token)
	}
	client := *target.client
	client.Timeout = 45*time.Second
	resp, requestError := client.Do(req)
	if requestError != nil {
		// No retry: deployment might already have started.
		return nil, dbxpluginsdk.NewError(-32000, "Stack update result is unknown; check Portainer before retrying")
	}
	defer resp.Body.Close()
	_, _ = io.Copy(io.Discard, io.LimitReader(resp.Body, maxResponseBody))
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return nil, dbxpluginsdk.NewError(-32000, fmt.Sprintf("Stack update returned HTTP %d; check Portainer before retrying (file or services may have changed)", resp.StatusCode))
	}
	return map[string]any{"success": true, "message": "Portainer accepted the stack update; check service rollout in the stack view."}, nil
}
