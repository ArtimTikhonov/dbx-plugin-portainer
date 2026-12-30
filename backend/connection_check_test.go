package main

import (
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

func TestConnectionCheckOnlyAuthenticatesAndReadsOneEndpoint(t *testing.T) {
	var paths []string
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		paths = append(paths, r.Method+" "+r.URL.Path)
		switch r.URL.Path {
		case "/api/auth":
			fmt.Fprint(w, `{"jwt":"eyJfake.payload.signature"}`)
		case "/api/endpoints":
			if r.Header.Get("Authorization") != "Bearer eyJfake.payload.signature" || r.URL.Query().Get("limit") != "1" || r.URL.Query().Get("excludeSnapshot") != "true" {
				t.Error("connection check must use authorized, small endpoint request")
			}
			fmt.Fprint(w, `[{"Id":1}]`)
		default:
			t.Errorf("unnecessary connection request: %s", r.URL.Path)
			http.NotFound(w, r)
		}
	}))
	defer server.Close()
	p := &plugin{sessions: map[string]*session{}}
	result, err := p.handleTest(loginLifecycle(t, server.URL, "password"))
	if err != nil || result.(map[string]any)["success"] != true {
		t.Fatalf("connection check failed: %#v %v", result, err)
	}
	if len(paths) != 2 || paths[0] != "POST /api/auth" || paths[1] != "GET /api/endpoints" {
		t.Fatalf("unexpected requests: %v", paths)
	}
}

func TestConnectionCheckSharesDeadlineAcrossAuthAndEndpoint(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/api/auth" {
			time.Sleep(30*time.Millisecond)
			fmt.Fprint(w, `{"jwt":"eyJfake.payload.signature"}`)
		} else if r.URL.Path == "/api/endpoints" {
			select {
			case <-r.Context().Done():
			case <-time.After(500*time.Millisecond):
			}
			fmt.Fprint(w, `[{"Id":1}]`)
		} else {
			t.Errorf("unexpected request: %s", r.URL.Path)
		}
	}))
	defer server.Close()
	target, err := buildSession(loginLifecycle(t, server.URL, "secret"))
	if err != nil {
		t.Fatal(err.Message)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 100*time.Millisecond)
	defer cancel()
	start := time.Now()
	_, err = target.verifyConnection(ctx)
	if err == nil || !strings.Contains(err.Message, "timed out") || strings.Contains(err.Message, "secret") {
		t.Fatalf("expected safe timeout diagnostic: %v", err)
	}
	if time.Since(start) > 400*time.Millisecond {
		t.Fatal("connection check did not honor the shared deadline")
	}
}

func TestConnectionCheckRejectsHTMLAndPermissionError(t *testing.T) {
	for _, status := range []int{http.StatusOK, http.StatusForbidden} {
		t.Run(http.StatusText(status), func(t *testing.T) {
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				if r.Method != http.MethodGet || r.URL.Path != "/api/endpoints" {
					t.Error("unexpected connection check request")
				}
				w.WriteHeader(status)
				fmt.Fprint(w, "<html>private-proxy-response</html>")
			}))
			defer server.Close()
			target := &session{baseURL:server.URL, token:"api-token", client:server.Client()}
			_, err := target.verifyConnection(context.Background())
			if err == nil || strings.Contains(err.Message, "private-proxy-response") {
				t.Fatalf("expected safe failure: %v", err)
			}
		})
	}
}
