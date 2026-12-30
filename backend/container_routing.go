package main

import (
	"net/http"
	"net/url"
	"strings"

	dbxpluginsdk "github.com/t8y2/dbx/plugins/sdk/go/dbx-plugin-sdk"
)

const portainerAgentTargetHeader = "X-PortainerAgent-Target"

// rememberContainerNodes caches server-provided routing information only.
// The cache is scoped to the authenticated session and environment; callers
// cannot supply an arbitrary target header through the workbench or MCP.
func (s *session) rememberContainerNodes(endpointID int, containers []dockerContainer, all bool) {
	nodes := map[string]string{}
	for _, container := range containers {
		node := strings.TrimSpace(container.NodeName)
		if container.ID != "" && node != "" && len(node) <= 255 && !strings.ContainsAny(node, "\r\n\x00") {
			nodes[container.ID] = node
		}
	}
	s.nodeMu.Lock()
	defer s.nodeMu.Unlock()
	if s.containerNodes == nil {
		s.containerNodes = map[int]map[string]string{}
	}
	if all || s.containerNodes[endpointID] == nil {
		s.containerNodes[endpointID] = nodes
		return
	}
	for id, node := range nodes {
		s.containerNodes[endpointID][id] = node
	}
}

func (s *session) containerNode(endpointID int, containerID string) string {
	s.nodeMu.RLock()
	defer s.nodeMu.RUnlock()
	return s.containerNodes[endpointID][containerID]
}

// containerGet routes inspect, logs and stats to the actual Swarm node.
// On 404 only, refresh the authorized inventory once to handle stale routing.
// Other errors (including 403) are not retried across nodes.
func (s *session) containerGet(endpoint endpointInfo, containerID, path string, query url.Values) ([]byte, *dbxpluginsdk.PluginError) {
	node := s.containerNode(endpoint.ID, containerID)
	body, status, pluginError := s.getWithNode(path, query, node)
	if status != http.StatusNotFound {
		return body, pluginError
	}
	if node == "" && endpoint.Type != endpointTypeAgentDocker && endpoint.Type != endpointTypeEdgeDocker {
		return body, pluginError
	}
	_, _, refreshError := listContainers(s, endpoint.ID, map[string]any{"all": true})
	if refreshError != nil {
		return nil, pluginError
	}
	newNode := s.containerNode(endpoint.ID, containerID)
	if newNode == "" || newNode == node {
		return nil, pluginError
	}
	body, _, pluginError = s.getWithNode(path, query, newNode)
	return body, pluginError
}
