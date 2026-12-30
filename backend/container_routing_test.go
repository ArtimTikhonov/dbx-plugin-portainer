package main

import (
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestAgentNodeRoutingForInspectLogsStats(t *testing.T) {
	var routed []string
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodGet {
			t.Errorf("unexpected method: %s", r.Method)
		}
		switch r.URL.Path {
		case "/api/endpoints/11":
			fmt.Fprint(w, `{"Id":11,"Type":2,"Status":1}`)
		case "/api/endpoints/11/docker/containers/json":
			if r.Header.Get(portainerAgentTargetHeader) != "" {
				t.Error("inventory must be aggregated")
			}
			fmt.Fprint(w, `[{"Id":"abc","NodeName":"worker-2","State":"running"}]`)
		case "/api/endpoints/11/docker/containers/abc/json",
			"/api/endpoints/11/docker/containers/abc/logs",
			"/api/endpoints/11/docker/containers/abc/stats":
			if r.Header.Get(portainerAgentTargetHeader) != "worker-2" {
				http.NotFound(w, r)
				return
			}
			routed = append(routed, r.URL.Path)
			if strings.HasSuffix(r.URL.Path, "/json") {
				fmt.Fprint(w, `{"Id":"abc","Name":"/app","State":{"Running":true}}`)
			} else if strings.HasSuffix(r.URL.Path, "/logs") {
				fmt.Fprint(w, "container log")
			} else {
				if r.URL.Query().Get("stream") != "false" {
					t.Error("stats must request a bounded sample")
				}
				fmt.Fprint(w, `{"memory_stats":{"usage":100,"limit":1000}}`)
			}
		default:
			t.Errorf("unexpected route %s", r.URL.Path)
			http.NotFound(w, r)
		}
	}))
	defer server.Close()
	target := &session{baseURL: server.URL, token: "test-token", client: server.Client()}
	instance := &plugin{sessions: map[string]*session{"conn": target}}
	values := map[string]any{"connectionId":"conn","endpointId":11,"containerId":"abc","node":"untrusted-arbitrary-node"}
	if _, err := instance.handleContainers(values); err != nil {
		t.Fatal(err.Message)
	}
	if _, err := instance.handleInspect(values); err != nil {
		t.Fatal(err.Message)
	}
	if _, err := instance.handleLogs(values); err != nil {
		t.Fatal(err.Message)
	}
	if _, err := instance.handleStats(values); err != nil {
		t.Fatal(err.Message)
	}
	if len(routed) != 3 {
		t.Fatalf("expected three routed requests, got %#v", routed)
	}
	if target.containerNode(12, "abc") != "" {
		t.Fatal("node cache escaped environment scope")
	}
}

func TestAgentRoutingRefreshesOnceOn404ButNot403(t *testing.T) {
	listCalls := 0
	getCalls := 0
	forbidden := false
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/api/endpoints/11":
			fmt.Fprint(w, `{"Id":11,"Type":2}`)
		case "/api/endpoints/11/docker/containers/json":
			listCalls++
			fmt.Fprint(w, `[{"Id":"abc","NodeName":"new-worker"}]`)
		case "/api/endpoints/11/docker/containers/abc/json":
			getCalls++
			if forbidden {
				w.WriteHeader(http.StatusForbidden)
				return
			}
			if r.Header.Get(portainerAgentTargetHeader) != "new-worker" {
				http.NotFound(w, r)
				return
			}
			fmt.Fprint(w, `{"Id":"abc"}`)
		default:
			http.NotFound(w, r)
		}
	}))
	defer server.Close()
	target := &session{baseURL: server.URL, token: "test-token", client: server.Client()}
	target.rememberContainerNodes(11, []dockerContainer{{ID:"abc",NodeName:"old-worker"}}, true)
	endpoint := endpointInfo{ID:11, Type:2}
	path := "/api/endpoints/11/docker/containers/abc/json"
	if _, err := target.containerGet(endpoint, "abc", path, nil); err != nil {
		t.Fatal(err.Message)
	}
	if listCalls != 1 || getCalls != 2 || target.containerNode(11, "abc") != "new-worker" {
		t.Fatalf("refresh counts: lists=%d gets=%d", listCalls, getCalls)
	}
	forbidden = true
	if _, err := target.containerGet(endpoint, "abc", path, nil); err == nil || !strings.Contains(err.Message, "403") {
		t.Fatal("expected forbidden error")
	}
	if listCalls != 1 || getCalls != 3 {
		t.Fatal("403 must not refresh node inventory")
	}
}

func TestAgentNodeHeaderSurvivesJWTRefresh(t *testing.T) {
	logins := 0
	requests := 0
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/api/auth" {
			logins++
			fmt.Fprintf(w, `{"jwt":"eyJfake.payload.signature%d"}`, logins)
			return
		}
		requests++
		if r.Header.Get(portainerAgentTargetHeader) != "worker" {
			t.Error("node header missing after authentication")
		}
		if requests == 1 {
			w.WriteHeader(http.StatusUnauthorized)
			return
		}
		fmt.Fprint(w, `{"Id":"abc"}`)
	}))
	defer server.Close()
	target, err := buildSession(loginLifecycle(t, server.URL, "password"))
	if err != nil {
		t.Fatal(err.Message)
	}
	target.rememberContainerNodes(11, []dockerContainer{{ID:"abc",NodeName:"worker"}}, true)
	if _, err := target.containerGet(endpointInfo{ID:11,Type:2}, "abc", "/api/endpoints/11/docker/containers/abc/json", nil); err != nil {
		t.Fatal(err.Message)
	}
	if logins != 2 || requests != 2 {
		t.Fatalf("expected exactly one refresh; logins=%d requests=%d",logins,requests)
	}
}
