package main

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestStackEditorScopedUpdate(t *testing.T) {
	const original = "services:\n  web:\n    image: nginx:1\n"
	const changed = "services:\n  web:\n    image: nginx:2\n"
	puts := 0
	server := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch {
		case r.Method == "GET" && r.URL.Path == "/api/stacks/7":
			fmt.Fprint(w, `{"Id":7,"Name":"demo","EndpointId":11,"Type":1,"Env":[{"name":"KEY","value":"test-secret"}]}`)
		case r.Method == "GET" && r.URL.Path == "/api/stacks/7/file":
			json.NewEncoder(w).Encode(stackFile{Content: original})
		case r.Method == "PUT" && r.URL.Path == "/api/stacks/7":
			puts++
			var body struct {
				StackFileContent string
				Env json.RawMessage
				Prune bool
			}
			if json.NewDecoder(r.Body).Decode(&body) != nil || body.StackFileContent != changed || body.Prune ||
				!strings.Contains(string(body.Env), "test-secret") || r.URL.Query().Get("endpointId") != "11" {
				t.Error("incorrect update body or scope")
			}
			fmt.Fprint(w, `{"secret":"test-secret"}`)
		default:
			t.Errorf("unexpected request %s %s", r.Method, r.URL.Path)
			http.NotFound(w, r)
		}
	}))
	defer server.Close()
	s := &session{baseURL: server.URL, token: "test-token", client: server.Client(), tlsVerified: true, allowStackUpdate: true}
	p := &plugin{sessions: map[string]*session{"conn":s}}
	v := map[string]any{"connectionId":"conn","endpointId":11,"stackId":7,"yaml":changed,"revision":stackRevision(original),"confirmName":"demo","backupConfirmed":true}
	res, err := p.handleStackFile(v)
	if err != nil { t.Fatal(err.Message) }
	b, _ := json.Marshal(res)
	if strings.Contains(string(b),"test-secret") || res.(map[string]any)["yaml"] != original { t.Fatal("invalid stack file output") }
	for _, field := range []string{"endpointId","revision","confirmName","backupConfirmed","yaml"} {
		prev := v[field]
		v[field] = nil
		if _, err := p.handleStackUpdate(v); err == nil { t.Fatalf("missing guard %s", field) }
		v[field] = prev
	}
	s.allowStackUpdate = false
	if _, err := p.handleStackUpdate(v); err == nil { t.Fatal("updates not disabled") }
	s.allowStackUpdate = true
	s.tlsVerified = false
	if _, err := p.handleStackUpdate(v); err == nil { t.Fatal("unverified TLS allowed") }
	s.tlsVerified = true
	v["revision"]="stale"
	if _, err := p.handleStackUpdate(v); err == nil { t.Fatal("stale revision allowed") }
	v["revision"]=stackRevision(original)
	v["endpointId"]=12
	if _, err := p.handleStackUpdate(v); err == nil { t.Fatal("foreign endpoint allowed") }
	v["endpointId"]=11
	v["yaml"]=original
	if _, err := p.handleStackUpdate(v); err == nil { t.Fatal("unchanged YAML allowed") }
	v["yaml"]=changed
	if puts != 0 { t.Fatal("unexpected writes") }
	res, err = p.handleStackUpdate(v)
	if err != nil { t.Fatal(err.Message) }
	b,_=json.Marshal(res)
	if puts != 1 || strings.Contains(string(b),"test-secret") { t.Fatal("unexpected update count or secret output") }
}

func TestStackEditorUnverifiedTLSExplicitOptIn(t *testing.T) {
	const yaml = "services:\n  web:\n    image: nginx\n"
	const changed = "services:\n  web:\n    image: nginx:2\n"
	puts := 0
	server := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch {
		case r.Method == "GET" && r.URL.Path == "/api/stacks/7":
			fmt.Fprint(w, `{"Id":7,"Name":"demo","EndpointId":11,"Type":1,"Env":[]}`)
		case r.Method == "GET" && r.URL.Path == "/api/stacks/7/file":
			json.NewEncoder(w).Encode(stackFile{Content: yaml})
		case r.Method == "PUT" && r.URL.Path == "/api/stacks/7":
			puts++
			fmt.Fprint(w, "{}")
		default:
			t.Errorf("unexpected request %s %s", r.Method, r.URL.Path)
			http.NotFound(w, r)
		}
	}))
	defer server.Close()
	lifecycle := lifecycleForServer(t, server.URL, "conn")
	config := lifecycle["connection"].(map[string]any)["external_config"].(map[string]any)
	config["allow_stack_update"] = true
	target, err := buildSession(lifecycle)
	if err != nil { t.Fatal(err.Message) }
	p := &plugin{sessions: map[string]*session{"conn": target}}
	values := map[string]any{"connectionId":"conn","endpointId":11,"stackId":7,"yaml":changed,"revision":stackRevision(yaml),"confirmName":"demo","backupConfirmed":true}
	if _, err := p.handleStackFile(values); err == nil { t.Fatal("unverified read without opt-in") }
	if _, err := p.handleStackUpdate(values); err == nil { t.Fatal("unverified write without opt-in") }
	config["allow_unverified_stack_tls"] = true
	target, err = buildSession(lifecycle)
	if err != nil { t.Fatal(err.Message) }
	p.sessions["conn"] = target
	res, err := p.handleStackFile(values)
	if err != nil { t.Fatal(err.Message) }
	if res.(map[string]any)["tlsVerified"] != false { t.Fatal("missing TLS warning flag") }
	if _, err := p.handleStackUpdate(values); err != nil { t.Fatal(err.Message) }
	if puts != 1 { t.Fatal("expected a single update") }
	target.baseURL = strings.Replace(server.URL, "https://", "http://", 1)
	if _, err := p.handleStackFile(values); err == nil { t.Fatal("plaintext read allowed") }
	if _, err := p.handleStackUpdate(values); err == nil { t.Fatal("plaintext write allowed") }
	if puts != 1 { t.Fatal("plaintext write reached server") }
}
