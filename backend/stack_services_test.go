package main

import (
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestStackServicesHistory(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter,r *http.Request) {
		if r.Method != "GET" { t.Error("not read-only") }
		switch r.URL.Path {
		case "/api/endpoints/11":
			fmt.Fprint(w,`{"Id":11,"Type":1}`)
		case "/api/endpoints/11/docker/services":
			fmt.Fprint(w,`[{"ID":"s1","Spec":{"Name":"demo_web","Labels":{"com.docker.stack.namespace":"demo"}}},{"ID":"s2","Spec":{"Name":"demo_idle","Labels":{"com.docker.stack.namespace":"demo"}}},{"ID":"other","Spec":{"Name":"other_web","Labels":{"com.docker.stack.namespace":"other"}}}]`)
		case "/api/endpoints/11/docker/tasks":
			if !strings.Contains(r.URL.Query().Get("filters"),"s1") || strings.Contains(r.URL.Query().Get("filters"),"other") { t.Error("bad filter") }
			fmt.Fprint(w,`[{"ID":"old","ServiceID":"s1","NodeID":"n1","Slot":1,"UpdatedAt":"2024-01-01","Status":{"State":"complete"}},{"ID":"new","ServiceID":"s1","NodeID":"n1","Slot":1,"UpdatedAt":"2024-01-02","Status":{"State":"running","ContainerStatus":{"ContainerID":"c1"}}},{"ID":"foreign","ServiceID":"other"}]`)
		case "/api/endpoints/11/docker/nodes":
			fmt.Fprint(w,`[{"ID":"n1","Description":{"Hostname":"worker"}}]`)
		default: t.Errorf("unexpected path %s",r.URL.Path);http.NotFound(w,r)
		}
	}))
	defer server.Close()
	p:= &plugin{sessions:map[string]*session{"conn": {baseURL:server.URL,token:"test-token",client:server.Client()}}}
	res,err:=p.handleStackServices(map[string]any{"connectionId":"conn","endpointId":11,"stack":"demo"})
	if err!=nil { t.Fatal(err.Message) }
	items:=res.(map[string]any)["items"].([]map[string]any)
	if len(items)!=2 || items[0]["name"]!="demo_idle" || items[1]["name"]!="demo_web" { t.Fatalf("incorrect services: %#v",items) }
	if p.sessions["conn"].containerNode(11,"c1")!="worker" || p.sessions["conn"].containerNode(12,"c1")!="" { t.Fatal("incorrect scoped route cache") }
	tasks:=items[1]["tasks"].([]map[string]any)
	if len(tasks)!=2 || tasks[0]["id"]!="new" || tasks[1]["state"]!="complete" || tasks[0]["node"]!="worker" || tasks[0]["containerId"]!="c1" { t.Fatalf("bad task history: %#v",tasks) }
}
