package main

import (
	"context"
	"encoding/json"
	"net/http"
	"net/url"
	"strings"
	"regexp"
	"time"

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

var swarmObjectID = regexp.MustCompile(`^[a-zA-Z0-9_-]{1,128}$`)

func validAgentNode(node string) bool {
	return node != "" && len(node) <= 255 && !strings.ContainsAny(node, "\r\n\x00")
}

// Remember exact task-to-container mappings from authorized Swarm results.
// The node is the name, not the Swarm node ID.
func (s *session) rememberSwarmRoutes(endpointID int, routes []dockerContainer) {
	s.rememberContainerNodes(endpointID, routes, false)
	s.nodeMu.Lock()
	defer s.nodeMu.Unlock()
	if s.containerTaskIDs == nil { s.containerTaskIDs = map[int]map[string]string{} }
	if s.containerTaskIDs[endpointID] == nil { s.containerTaskIDs[endpointID] = map[string]string{} }
	for _, route := range routes {
		if route.ID != "" && swarmObjectID.MatchString(route.Labels["com.docker.swarm.task.id"]) {
			s.containerTaskIDs[endpointID][route.ID] = route.Labels["com.docker.swarm.task.id"]
		}
	}
}

func (s *session) taskIDForContainer(endpointID int, c dockerContainer) string {
	if task := c.Labels["com.docker.swarm.task.id"]; task != "" { return task }
	s.nodeMu.RLock()
	defer s.nodeMu.RUnlock()
	return s.containerTaskIDs[endpointID][c.ID]
}

// Legacy Portainer may omit NodeName in the container inventory. Resolve
// the exact task and node through fresh authorized Docker manager reads.
func (s *session) resolveSwarmTaskNode(ctx context.Context, endpoint endpointInfo, c dockerContainer) (string, *dbxpluginsdk.PluginError) {
	taskID := s.taskIDForContainer(endpoint.ID, c)
	if !swarmObjectID.MatchString(taskID) {
		return "", dbxpluginsdk.NewError(-32000, "No verified Swarm task mapping for this container")
	}
	taskPath, err := dockerProxyPathForType(endpoint.ID, endpoint.Type, "tasks/"+taskID)
	if err != nil { return "", err }
	body, _, err := s.getWithNodeContext(ctx, taskPath, nil, "")
	if err != nil { return "", err }
	var task swarmTask
	if json.Unmarshal(body, &task) != nil || task.ID != taskID ||
		task.Status.ContainerStatus.ContainerID != c.ID || !swarmObjectID.MatchString(task.NodeID) {
		return "", dbxpluginsdk.NewError(-32000, "Swarm task no longer matches the selected container")
	}
	nodePath, err := dockerProxyPathForType(endpoint.ID, endpoint.Type, "nodes/"+task.NodeID)
	if err != nil { return "", err }
	body, _, err = s.getWithNodeContext(ctx, nodePath, nil, "")
	if err != nil { return "", err }
	var node swarmNode
	if json.Unmarshal(body, &node) != nil || node.ID != task.NodeID || !validAgentNode(strings.TrimSpace(node.Description.Hostname)) {
		return "", dbxpluginsdk.NewError(-32000, "Unable to resolve the Swarm task node name")
	}
	return strings.TrimSpace(node.Description.Hostname), nil
}

func (s *session) refreshContainerRoute(endpoint endpointInfo, id string) string {
	ctx, cancel := context.WithTimeout(context.Background(), 8*time.Second)
	defer cancel()
	path, err := dockerProxyPathForType(endpoint.ID, endpoint.Type, "containers/json")
	if err != nil { return "" }
	body, _, err := s.getWithNodeContext(ctx, path, url.Values{"all":{"1"}}, "")
	if err != nil { return "" }
	containers, err := decodeContainers(body)
	if err != nil { return "" }
	s.rememberContainerNodes(endpoint.ID, containers, true)
	for _, c := range containers {
		if c.ID != id { continue }
		if node := strings.TrimSpace(c.NodeName); validAgentNode(node) { return node }
		if node, err := s.resolveSwarmTaskNode(ctx, endpoint, c); err == nil {
			s.rememberContainerNodes(endpoint.ID, []dockerContainer{{ID:id,NodeName:node}}, false)
			return node
		}
		break
	}
	return ""
}

// Route reads to the actual node, including when inventory omits NodeName.
// Only retry a failed read after discovering a different verified target.
func (s *session) containerGet(endpoint endpointInfo, containerID, path string, query url.Values) ([]byte, *dbxpluginsdk.PluginError) {
	node := s.containerNode(endpoint.ID, containerID)
	agent := endpoint.Type == endpointTypeAgentDocker || endpoint.Type == endpointTypeEdgeDocker
	refreshed := false
	if node == "" && agent {
		node = s.refreshContainerRoute(endpoint, containerID)
		refreshed = true
	}
	ctx, cancel := context.WithTimeout(context.Background(), 25*time.Second)
	defer cancel()
	body, status, pluginError := s.getWithNodeContext(ctx, path, query, node)
	if status != http.StatusNotFound || refreshed || (node == "" && !agent) {
		return body, pluginError
	}
	newNode := s.refreshContainerRoute(endpoint, containerID)
	if newNode == "" || newNode == node {
		return nil, pluginError
	}
	body, _, pluginError = s.getWithNodeContext(ctx, path, query, newNode)
	return body, pluginError
}
