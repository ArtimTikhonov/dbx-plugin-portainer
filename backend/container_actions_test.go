package main

import (
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestContainerActionsRouteAndConfirm(t *testing.T) {
	id := strings.Repeat("a",64)
	status := "running"
	started := "2026-01-01T00:00:00Z"
	action := ""
	expectedMethod := ""
	expectedSuffix := ""
	writes := 0
	server := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter,r *http.Request) {
		base := "/api/endpoints/11/docker/containers"
		switch {
		case r.Method=="GET" && r.URL.Path=="/api/endpoints/11":
			fmt.Fprint(w,`{"Id":11,"Type":2}`)
		case r.Method=="GET" && r.URL.Path==base+"/json":
			if r.URL.Query().Get("all")!="1" { t.Error("expected full inventory") }
			fmt.Fprintf(w,`[{"Id":%q,"NodeName":"worker","Names":["/demo"]}]`,id)
		case r.Method=="GET" && r.URL.Path==base+"/"+id+"/json":
			if r.Header.Get(portainerAgentTargetHeader)!="worker" { t.Error("inspect must route to the actual node") }
			fmt.Fprintf(w,`{"Id":%q,"Name":"/demo","State":{"Status":%q,"StartedAt":%q}}`,id,status,started)
		case r.Method!="GET":
			writes++
			if r.URL.Path!=base+"/"+id+expectedSuffix || r.Method!=expectedMethod || r.Header.Get(portainerAgentTargetHeader)!="worker" || r.Header.Get("X-API-Key")!="test-token" {
				t.Errorf("incorrect %s method, path, route or credential",action)
			}
			if action=="remove" && (r.URL.Query().Get("force")!="false" || r.URL.Query().Get("v")!="false") {
				t.Error("unsafe remove")
			}
			w.WriteHeader(http.StatusNoContent)
		default:
			t.Errorf("unexpected request %s %s",r.Method,r.URL.Path);http.NotFound(w,r)
		}
	}))
	defer server.Close()
	s := &session{baseURL:server.URL,token:"test-token",client:server.Client(),tlsVerified:true,allowContainerActions:true}
	p := &plugin{sessions:map[string]*session{"conn":s}}
	v := map[string]any{"connectionId":"conn","endpointId":11,"containerId":id,"action":"stop","expectedState":"running","expectedStartedAt":started,"confirmName":"demo","confirmed":true,"node":"untrusted"}
	s.allowContainerActions=false
	if _,err:=p.handleContainerAction(v);err==nil { t.Fatal("missing opt-in accepted") }
	s.allowContainerActions=true
	s.tlsVerified=false
	if _,err:=p.handleContainerAction(v);err==nil { t.Fatal("unverified TLS accepted without separate opt-in") }
	s.tlsVerified=true
	for _,field:=range []string{"confirmed","expectedStartedAt","confirmName","expectedState","containerId","action","endpointId"} {
		prev:=v[field];v[field]=nil
		if _,err:=p.handleContainerAction(v);err==nil { t.Fatalf("missing guard %s",field) }
		v[field]=prev
	}
	v["action"]="remove"
	if _,err:=p.handleContainerAction(v);err==nil { t.Fatal("running remove accepted") }
	v["action"]="stop"
	v["expectedStartedAt"]="stale"
	if _,err:=p.handleContainerAction(v);err==nil { t.Fatal("stale inspect accepted") }
	v["expectedStartedAt"]=started
	v["containerId"]=strings.Repeat("b",64)
	if _,err:=p.handleContainerAction(v);err==nil { t.Fatal("foreign container accepted") }
	v["containerId"]=id
	if writes!=0 { t.Fatal("unexpected write during guard checks") }
	for _,test:=range []struct{action,state,method,suffix string}{
		{"start","exited","POST","/start"},
		{"stop","running","POST","/stop"},
		{"restart","running","POST","/restart"},
		{"kill","running","POST","/kill"},
		{"pause","running","POST","/pause"},
		{"resume","paused","POST","/unpause"},
		{"remove","exited","DELETE",""},
	} {
		action,status,expectedMethod,expectedSuffix=test.action,test.state,test.method,test.suffix
		v["action"],v["expectedState"]=action,status
		if _,err:=p.handleContainerAction(v);err!=nil { t.Fatalf("%s rejected: %s",action,err.Message) }
	}
	if writes!=7 { t.Fatalf("expected exactly seven writes, got %d",writes) }
}

func TestContainerActionTLSOptInDoesNotAllowHTTP(t *testing.T) {
	s := &session{baseURL:"https://test.invalid",allowContainerActions:true,allowUnverifiedContainerTLS:true}
	if err:=s.containerActionPermission();err!=nil { t.Fatal(err.Message) }
	s.baseURL="http://test.invalid"
	if err:=s.containerActionPermission();err==nil { t.Fatal("unencrypted writes allowed") }
}

func TestContainerActionPermissionFromLifecycleOnly(t *testing.T) {
	values:=lifecycleForServer(t,"https://127.0.0.1:9443","conn")
	values["allow_container_actions"]=true
	values["allow_unverified_container_tls"]=true
	s,err:=buildSession(values)
	if err!=nil { t.Fatal(err.Message) }
	if s.allowContainerActions || s.allowUnverifiedContainerTLS { t.Fatal("untrusted request flags enabled actions") }
	config:=values["connection"].(map[string]any)["external_config"].(map[string]any)
	config["allow_container_actions"]=true
	config["allow_unverified_container_tls"]=true
	s,err=buildSession(values)
	if err!=nil { t.Fatal(err.Message) }
	if s.containerActionPermission()!=nil { t.Fatal("explicit connection opt-in not accepted") }
}
