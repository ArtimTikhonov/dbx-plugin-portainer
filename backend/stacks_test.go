package main

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestStackInventoryLegacyPortainerAndSwarm(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodGet {
			t.Errorf("unexpected method: %s", r.Method)
		}
		switch r.URL.Path {
		case "/api/endpoints/11":
			fmt.Fprint(w, `{"Id":11,"Type":1,"Name":"primary","Status":1}`)
		case "/api/endpoints/11/docker/containers/json":
			if r.URL.Query().Get("all") != "1" {
				t.Error("stopped containers must be included")
			}
			fmt.Fprint(w, `[
				{"Id":"a","Names":["/app"],"State":"running","Labels":{"com.docker.swarm.service.id":"svc1"}},
				{"Id":"b","Names":["/task"],"State":"exited","Labels":{"com.docker.stack.namespace":"external","com.docker.swarm.service.name":"external_worker"}},
				{"Id":"c","Names":["/compose"],"State":"running","Labels":{"com.docker.compose.project":"compose","com.docker.compose.service":"web"}},
				{"Id":"d","Names":["/standalone"],"State":"running"}]`)
		case "/api/stacks":
			fmt.Fprint(w, `[
				{"Id":1,"Name":"legacy","Type":1,"EndpointId":99,"SwarmId":"cluster-a","Env":[{"value":"must-not-leak"}]},
				{"Id":2,"Name":"stopped","Type":2,"EndpointId":11,"Status":2},
				{"Id":3,"Name":"foreign","Type":2,"EndpointId":99},
				{"Id":4,"Name":"foreign-swarm","Type":1,"EndpointId":99,"SwarmId":"cluster-b"}]`)
		case "/api/endpoints/11/docker/services":
			fmt.Fprint(w, `[
				{"ID":"svc1","Spec":{"Name":"legacy_web","Labels":{"com.docker.stack.namespace":"legacy"},"TaskTemplate":{"ContainerSpec":{"Env":["SECRET=must-not-leak"]}}}},
				{"ID":"svc2","Spec":{"Name":"external_worker","Labels":{"com.docker.stack.namespace":"external"}}},
				{"ID":"svc3","Spec":{"Name":"external_idle","Labels":{"com.docker.stack.namespace":"external"}}}]`)
		case "/api/endpoints/11/docker/info":
			fmt.Fprint(w, `{"Swarm":{"Cluster":{"ID":"cluster-a"}}}`)
		default:
			t.Errorf("unexpected path: %s", r.URL.Path)
			http.NotFound(w, r)
		}
	}))
	defer server.Close()
	target := &session{baseURL: server.URL, token: "test-token", client: server.Client()}
	instance := &plugin{sessions: map[string]*session{"conn": target}}
	values := map[string]any{"connectionId": "conn", "endpointId": 11}
	result, pluginError := instance.handleStacks(values)
	if pluginError != nil {
		t.Fatal(pluginError.Message)
	}
	payload := result.(map[string]any)
	groups := map[string]map[string]any{}
	for _, group := range payload["items"].([]map[string]any) {
		groups[group["name"].(string)] = group
	}
	if len(groups) != 5 || groups["foreign"] != nil || groups["foreign-swarm"] != nil {
		t.Fatalf("unexpected stack groups: %#v", groups)
	}
	if groups["legacy"]["managed"] != true || groups["legacy"]["containers"] != 1 || groups["legacy"]["services"] != 1 {
		t.Fatalf("legacy stack incorrect: %#v", groups["legacy"])
	}
	if groups["stopped"]["containers"] != 0 || groups["stopped"]["statusLabel"] != "inactive" {
		t.Fatalf("stopped stack missing: %#v", groups["stopped"])
	}
	if groups["external"]["services"] != 2 || groups["external"]["containers"] != 1 || groups[noStackName]["containers"] != 1 || groups["compose"]["containers"] != 1 {
		t.Fatalf("stack counts incorrect: %#v", groups)
	}
	encoded, _ := json.Marshal(payload)
	if strings.Contains(string(encoded), "must-not-leak") || !strings.Contains(string(encoded), `"stack":"legacy"`) {
		t.Fatal("incorrect container membership or secret exposure")
	}
	values["stack"] = "legacy"
	result, pluginError = instance.handleStackContainers(values)
	if pluginError != nil {
		t.Fatal(pluginError.Message)
	}
	items := result.(map[string]any)["items"].([]map[string]any)
	if len(items) != 1 || items[0]["id"] != "a" {
		t.Fatalf("stack drill-down incorrect: %#v", items)
	}
}

func TestStackInventoryFallbackOnRestrictedStandalone(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/api/endpoints/11":
			fmt.Fprint(w, `{"Id":11,"Type":1}`)
		case "/api/endpoints/11/docker/containers/json":
			fmt.Fprint(w, `[{"Id":"a","Labels":{"com.docker.compose.project":"app"}}]`)
		case "/api/stacks":
			w.WriteHeader(http.StatusForbidden)
		case "/api/endpoints/11/docker/services":
			w.WriteHeader(http.StatusServiceUnavailable)
		default:
			t.Errorf("unexpected path: %s", r.URL.Path)
			http.NotFound(w, r)
		}
	}))
	defer server.Close()
	instance := &plugin{sessions: map[string]*session{"conn": {baseURL: server.URL, token: "test-token", client: server.Client()}}}
	result, pluginError := instance.handleStacks(map[string]any{"connectionId": "conn", "endpointId": 11})
	if pluginError != nil {
		t.Fatal(pluginError.Message)
	}
	payload := result.(map[string]any)
	items := payload["items"].([]map[string]any)
	if len(items) != 1 || items[0]["name"] != "app" || !strings.Contains(payload["warning"].(string), "403") {
		t.Fatalf("expected labelled fallback with warning: %#v", payload)
	}
}

func TestStackInventoryDoesNotQueryDockerForKubernetes(t *testing.T) {
	inventory := loadStackInventory(nil, endpointInfo{Platform: "kubernetes"}, nil)
	if len(inventory.managed) != 0 || len(inventory.services) != 0 || inventory.warning != "" {
		t.Fatalf("unexpected Kubernetes inventory: %#v", inventory)
	}
}
