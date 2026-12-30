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

func TestLegacyMissingNodeNameUsesExactSwarmTask(t *testing.T) {
	id := strings.Repeat("a",64)
	writes := 0
	inspectCalls := 0
	mismatch := false
	server := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter,r *http.Request) {
		base := "/api/endpoints/11/docker"
		switch r.URL.Path {
		case "/api/endpoints/11":
			fmt.Fprint(w,`{"Id":11,"Type":2}`)
		case base+"/containers/json":
			fmt.Fprintf(w,`[{"Id":%q,"Labels":{"com.docker.swarm.task.id":"task123"}}]`,id)
		case base+"/tasks/task123":
			taskContainerID := id
			if mismatch { taskContainerID = strings.Repeat("b",64) }
			fmt.Fprintf(w,`{"ID":"task123","NodeID":"node1","Status":{"ContainerStatus":{"ContainerID":%q}}}`,taskContainerID)
		case base+"/nodes/node1":
			fmt.Fprint(w,`{"ID":"node1","Description":{"Hostname":"worker-host"}}`)
		case base+"/containers/"+id+"/json":
			inspectCalls++
			if r.Header.Get(portainerAgentTargetHeader)!="worker-host" { t.Error("missing verified node hostname"); http.NotFound(w,r);return }
			fmt.Fprintf(w,`{"Id":%q,"Name":"/demo","State":{"Status":"running","StartedAt":"start"}}`,id)
		case base+"/containers/"+id+"/restart":
			writes++
			if r.Method!="POST" || r.Header.Get(portainerAgentTargetHeader)!="worker-host" { t.Error("incorrect write target") }
			w.WriteHeader(204)
		default:
			t.Errorf("unexpected path %s",r.URL.Path);http.NotFound(w,r)
		}
	}))
	defer server.Close()
	target:= &session{baseURL:server.URL, client:server.Client(),token:"test",tlsVerified:true,allowContainerActions:true}
	p:= &plugin{sessions:map[string]*session{"conn":target}}
	v:=map[string]any{"connectionId":"conn","endpointId":11,"containerId":id,"action":"restart","confirmed":true,"expectedStartedAt":"start","expectedState":"running","confirmName":"demo","node":"foreign"}
	result,err:=p.handleInspect(v)
	if err!=nil { t.Fatal(err.Message) }
	if result.(map[string]any)["node"]!="worker-host" { t.Fatal("resolved node missing from inspect") }
	if _,err:=p.handleContainerAction(v);err!=nil { t.Fatal(err.Message) }
	mismatch=true
	if _,err:=p.handleContainerAction(v);err==nil { t.Fatal("stale task identity allowed") }
	if writes!=1 || inspectCalls!=2 { t.Fatalf("writes=%d inspections=%d",writes,inspectCalls) }
}
