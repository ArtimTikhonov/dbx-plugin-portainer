package main

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"regexp"
	"strings"
	"time"

	dbxpluginsdk "github.com/t8y2/dbx/plugins/sdk/go/dbx-plugin-sdk"
)

var fullContainerID = regexp.MustCompile(`^[a-f0-9]{64}$`)

func actionAllowed(action, state string) bool {
	switch action {
	case "start":
		return state == "created" || state == "exited"
	case "stop", "restart", "kill", "pause":
		return state == "running"
	case "resume":
		return state == "paused"
	case "remove":
		return state == "created" || state == "exited" || state == "dead"
	}
	return false
}

func (s *session) containerActionPermission() *dbxpluginsdk.PluginError {
	if !s.allowContainerActions {
		return dbxpluginsdk.NewError(-32000, "Container actions are disabled. Enable Allow container actions in connection settings and reconnect.")
	}
	parsed, err := url.Parse(s.baseURL)
	if err != nil || parsed.Scheme != "https" {
		return dbxpluginsdk.NewError(-32000, "Container actions require HTTPS")
	}
	if !s.tlsVerified && !s.allowUnverifiedContainerTLS {
		return dbxpluginsdk.NewError(-32000, "Container actions require verified TLS by default; explicit unverified TLS opt-in is available for isolated test servers.")
	}
	return nil
}

// Revalidate the selected environment, inventory and exact container identity.
// No write is sent to a node supplied by the caller; the fresh inventory
// supplies the agent target. No secrets from inspect are returned.
func (p *plugin) handleContainerAction(values map[string]any) (any, *dbxpluginsdk.PluginError) {
	s, err := p.pickSession(values)
	if err != nil { return nil, err }
	if err := s.containerActionPermission(); err != nil { return nil, err }
	endpointID := toInt(values["endpointId"])
	id := toStr(values["containerId"])
	action := toStr(values["action"])
	expectedState := toStr(values["expectedState"])
	expectedName := toStr(values["confirmName"])
	confirmed, _ := values["confirmed"].(bool)
	if endpointID <= 0 || !fullContainerID.MatchString(id) || !confirmed || expectedName == "" || !actionAllowed(action, expectedState) {
		return nil, dbxpluginsdk.NewError(-32602, "Invalid container action, identity, expected state or confirmation")
	}
	s.containerWriteMu.Lock()
	defer s.containerWriteMu.Unlock()
	ctx, cancel := context.WithTimeout(context.Background(), 40*time.Second)
	defer cancel()
	read := func(path string, query url.Values, node string, dest any) *dbxpluginsdk.PluginError {
		body, _, err := s.getWithNodeContext(ctx, path, query, node)
		if err != nil { return err }
		if json.Unmarshal(body, dest) != nil {
			return dbxpluginsdk.NewError(-32000, "Unexpected Portainer response during container action preflight")
		}
		return nil
	}
	var raw map[string]any
	if err := read(fmt.Sprintf("/api/endpoints/%d", endpointID), url.Values{"excludeSnapshot":{"true"}}, "", &raw); err != nil { return nil, err }
	endpoint := decodeEndpointInfo(raw)
	if endpoint.ID != endpointID || endpoint.Platform != "docker" {
		return nil, dbxpluginsdk.NewError(-32602, "Container actions require the selected Docker environment")
	}
	path, err := dockerProxyPathForType(endpointID, endpoint.Type, "containers")
	if err != nil { return nil, err }
	var inventory []dockerContainer
	if err := read(path+"/json", url.Values{"all":{"1"}}, "", &inventory); err != nil { return nil, err }
	found := false
	node := ""
	var selected dockerContainer
	for _, c := range inventory {
		if c.ID != id { continue }
		if found { return nil, dbxpluginsdk.NewError(-32000, "Ambiguous container identity; reload the environment") }
		found = true
		selected = c
		node = strings.TrimSpace(c.NodeName)
	}
	if found && node == "" && (s.taskIDForContainer(endpointID, selected) != "" || endpoint.Type == endpointTypeAgentDocker || endpoint.Type == endpointTypeEdgeDocker) {
		node, err = s.resolveSwarmTaskNode(ctx, endpoint, selected)
		if err != nil { return nil, err }
	}
	if !found || len(node)>255 || strings.ContainsAny(node,"\r\n\x00") ||
		(node=="" && (endpoint.Type==endpointTypeAgentDocker || endpoint.Type==endpointTypeEdgeDocker)) {
		return nil, dbxpluginsdk.NewError(-32000, "Container or agent target not available in the selected environment; reload")
	}
	path += "/"+id
	var detail struct {
		ID string `json:"Id"`
		Name string `json:"Name"`
		State struct {
			Status string `json:"Status"`
			StartedAt string `json:"StartedAt"`
		} `json:"State"`
	}
	if err := read(path+"/json", nil, node, &detail); err != nil { return nil, err }
	if detail.ID != id || strings.TrimPrefix(detail.Name,"/") != expectedName ||
		detail.State.Status != expectedState || !actionAllowed(action,detail.State.Status) ||
		detail.State.StartedAt != toStr(values["expectedStartedAt"]) {
		return nil, dbxpluginsdk.NewError(-32000, "Container identity or state changed; reload and confirm again")
	}
	method := http.MethodPost
	query := url.Values{}
	switch action {
	case "remove":
		method = http.MethodDelete
		// Deliberately never force-remove or remove volumes.
		query.Set("force","false")
		query.Set("v","false")
	case "resume":
		path += "/unpause"
	case "stop", "restart":
		path += "/"+action
		query.Set("t","10")
	default:
		path += "/"+action
	}
	if len(query)>0 { path += "?"+query.Encode() }
	token, err := s.credential(ctx,"")
	if err != nil { return nil, err }
	req, requestErr := http.NewRequestWithContext(ctx,method,s.baseURL+path,nil)
	if requestErr != nil { return nil, dbxpluginsdk.NewError(-32000, "Could not build container action request") }
	if s.loginUsername!="" || looksLikeJWT(token) {
		req.Header.Set("Authorization","Bearer "+token)
	} else {
		req.Header.Set("X-API-Key",token)
	}
	if node!="" { req.Header.Set(portainerAgentTargetHeader,node) }
	req.Header.Set("Accept","application/json")
	if ctx.Err()!=nil { return nil, dbxpluginsdk.NewError(-32000, "Container action preflight timed out; no action sent") }
	resp, requestErr := s.client.Do(req)
	if requestErr!=nil {
		return nil, dbxpluginsdk.NewError(-32000, "Container action result is unknown; check Portainer before retrying")
	}
	defer resp.Body.Close()
	_,_ = io.Copy(io.Discard,io.LimitReader(resp.Body, maxResponseBody))
	if resp.StatusCode==http.StatusNotModified && (action=="start" || action=="stop") {
		return map[string]any{"success":true,"message":"Container is already in the requested state. Reload to check."},nil
	}
	if resp.StatusCode<200 || resp.StatusCode>=300 {
		return nil, dbxpluginsdk.NewError(-32000,fmt.Sprintf("Container action returned HTTP %d; check Portainer before retrying",resp.StatusCode))
	}
	return map[string]any{"success":true,"message":"Portainer accepted the action. Reloading container state."},nil
}
