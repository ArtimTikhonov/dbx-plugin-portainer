package main

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func loginLifecycle(t *testing.T, serverURL, password string) map[string]any {
	t.Helper()
	values := lifecycleForServer(t, serverURL, "login-test")
	conn := values["connection"].(map[string]any)
	cfg := conn["external_config"].(map[string]any)
	cfg["auth_mode"] = "password"
	cfg["login_username"] = "tester"
	conn["connection_secrets"] = map[string]any{"login_password": password}
	return values
}

func TestPasswordLoginLegacyStatusAndRefresh(t *testing.T) {
	const password = " test-password "
	loginCount := 0
	endpointCount := 0
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/api/auth" {
			if r.Method != http.MethodPost || r.Header.Get("Content-Type") != "application/json" {
				t.Errorf("incorrect login request")
			}
			var payload map[string]string
			if err := json.NewDecoder(r.Body).Decode(&payload); err != nil || payload["Username"] != "tester" || payload["Password"] != password {
				t.Error("incorrect authentication payload")
			}
			loginCount++
			fmt.Fprintf(w, `{"jwt":"eyJfake.payload.signature%d"}`, loginCount)
			return
		}
		if r.Method != http.MethodGet || r.Header.Get("X-API-Key") != "" || r.Header.Get("Authorization") != fmt.Sprintf("Bearer eyJfake.payload.signature%d", loginCount) {
			t.Error("expected read-only bearer request")
		}
		switch r.URL.Path {
		case "/api/system/status":
			http.NotFound(w, r)
		case "/api/status":
			fmt.Fprint(w, `{"Version":"1.23.0"}`)
		case "/api/endpoints":
			endpointCount++
			if endpointCount == 1 {
				w.WriteHeader(http.StatusUnauthorized)
				return
			}
			fmt.Fprint(w, `[{"Id":1,"Name":"local","Type":1,"Status":1}]`)
		default:
			t.Errorf("unexpected API route: %s", r.URL.Path)
			http.NotFound(w, r)
		}
	}))
	defer server.Close()
	target, pluginError := buildSession(loginLifecycle(t, server.URL, password))
	if pluginError != nil {
		t.Fatalf("buildSession failed: %s", pluginError.Message)
	}
	if body, pluginError := target.get("/api/system/status", nil); pluginError != nil || !strings.Contains(string(body), "1.23.0") {
		t.Fatal("legacy status fallback failed")
	}
	if body, pluginError := target.get("/api/endpoints", nil); pluginError != nil || !strings.Contains(string(body), "local") {
		t.Fatal("GET after JWT refresh failed")
	}
	if loginCount != 2 || endpointCount != 2 {
		t.Fatalf("login=%d endpoints=%d; expected 2 each", loginCount, endpointCount)
	}
}

func TestLoginRejectsForbiddenWithoutRefresh(t *testing.T) {
	logins := 0
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/api/auth" {
			logins++
			fmt.Fprint(w, `{"jwt":"eyJfake.payload.signature"}`)
			return
		}
		w.WriteHeader(http.StatusForbidden)
		fmt.Fprint(w, "private-response-must-not-leak")
	}))
	defer server.Close()
	target, pluginError := buildSession(loginLifecycle(t, server.URL, "secret"))
	if pluginError != nil {
		t.Fatal("unexpected session error")
	}
	_, pluginError = target.get("/api/endpoints", nil)
	if pluginError == nil || !strings.Contains(pluginError.Message, "403") || strings.Contains(pluginError.Message, "private-response") || logins != 1 {
		t.Fatal("forbidden must not retry or reveal response content")
	}
}

func TestLoginPasswordMustComeFromSecretBinding(t *testing.T) {
	values := loginLifecycle(t, "http://127.0.0.1:9000", "secret")
	conn := values["connection"].(map[string]any)
	delete(conn, "connection_secrets")
	cfg := conn["external_config"].(map[string]any)
	cfg["login_password"] = "plaintext"
	if _, pluginError := buildSession(values); pluginError == nil {
		t.Fatal("plaintext config password accepted")
	}
}

func TestLoginRefusesRemotePlainHTTP(t *testing.T) {
	target, pluginError := buildSession(loginLifecycle(t, "http://example.invalid:9000", "secret"))
	if pluginError != nil {
		t.Fatal("unexpected session error")
	}
	_, pluginError = target.get("/api/endpoints", nil)
	if pluginError == nil || !strings.Contains(pluginError.Message, "requires HTTPS") {
		t.Fatal("remote plaintext authentication must be rejected before sending")
	}
}

func TestLoginFailureDoesNotExposeBody(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusUnprocessableEntity)
		fmt.Fprint(w, "secret-echo-from-upstream")
	}))
	defer server.Close()
	target, pluginError := buildSession(loginLifecycle(t, server.URL, "secret-echo-from-upstream"))
	if pluginError != nil {
		t.Fatal("unexpected session error")
	}
	_, pluginError = target.get("/api/endpoints", nil)
	if pluginError == nil || strings.Contains(pluginError.Message, "secret-echo-from-upstream") {
		t.Fatal("login error leaked a secret")
	}
}
