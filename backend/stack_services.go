package main

import (
	"encoding/json"
	"net/url"
	"sort"
	"strings"

	dbxpluginsdk "github.com/t8y2/dbx/plugins/sdk/go/dbx-plugin-sdk"
)

type swarmTask struct {
	ID           string `json:"ID"`
	ServiceID    string `json:"ServiceID"`
	NodeID       string `json:"NodeID"`
	Slot         int    `json:"Slot"`
	UpdatedAt    string `json:"UpdatedAt"`
	DesiredState string `json:"DesiredState"`
	Status       struct {
		State           string `json:"State"`
		Timestamp       string `json:"Timestamp"`
		ContainerStatus struct {
			ContainerID string `json:"ContainerID"`
		} `json:"ContainerStatus"`
	} `json:"Status"`
}

type swarmNode struct {
	ID          string `json:"ID"`
	Description struct {
		Hostname string `json:"Hostname"`
	} `json:"Description"`
}

func (p *plugin) handleStackServices(values map[string]any) (any, *dbxpluginsdk.PluginError) {
	target, err := p.pickSession(values)
	if err != nil {
		return nil, err
	}
	endpointID, stack := toInt(values["endpointId"]), toStr(values["stack"])
	if endpointID <= 0 || stack == "" || stack == noStackName {
		return nil, dbxpluginsdk.NewError(-32602, "Missing Docker stack or endpoint")
	}
	_, endpoint, err := endpointDetails(target, endpointID, false)
	if err != nil {
		return nil, err
	}
	servicePath, err := dockerProxyPathForType(endpointID, endpoint.Type, "services")
	if err != nil {
		return nil, err
	}
	var services []swarmService
	if err := target.getJSON(servicePath, nil, &services, "Docker services"); err != nil {
		return nil, err
	}
	byID := map[string]map[string]any{}
	ids := []string{}
	for _, service := range services {
		if strings.TrimSpace(service.Spec.Labels[swarmStackLabel]) != stack || service.ID == "" || service.Spec.Name == "" {
			continue
		}
		ids = append(ids, service.ID)
		byID[service.ID] = map[string]any{"id": service.ID, "name": service.Spec.Name, "tasks": []map[string]any{}}
	}
	if len(ids) == 0 {
		return map[string]any{"items": []map[string]any{}}, nil
	}
	filters, _ := json.Marshal(map[string][]string{"service": ids})
	taskPath, err := dockerProxyPathForType(endpointID, endpoint.Type, "tasks")
	if err != nil {
		return nil, err
	}
	var tasks []swarmTask
	if err := target.getJSON(taskPath, url.Values{"filters": {string(filters)}}, &tasks, "Docker tasks"); err != nil {
		return nil, err
	}
	// Resolve node names best effort. No raw node specs or task error messages
	// (which could contain credentials) are exposed.
	nodes := map[string]string{}
	nodePath, pathErr := dockerProxyPathForType(endpointID, endpoint.Type, "nodes")
	var rawNodes []swarmNode
	if pathErr == nil && target.getJSON(nodePath, nil, &rawNodes, "Docker nodes") == nil {
		for _, node := range rawNodes {
			nodes[node.ID] = node.Description.Hostname
		}
	}
	routes := []dockerContainer{}
	for _, task := range tasks {
		item, ok := byID[task.ServiceID]
		if !ok || task.ID == "" {
			continue
		}
		node := nodes[task.NodeID]
		if validAgentNode(strings.TrimSpace(node)) && task.Status.ContainerStatus.ContainerID != "" {
			routes = append(routes, dockerContainer{ID:task.Status.ContainerStatus.ContainerID, NodeName:node, Labels:map[string]string{"com.docker.swarm.task.id":task.ID}})
		}
		if node == "" {
			node = task.NodeID
		}
		item["tasks"] = append(item["tasks"].([]map[string]any), map[string]any{
			"id": task.ID, "state": task.Status.State, "desiredState": task.DesiredState,
			"slot": task.Slot, "node": node, "updatedAt": task.UpdatedAt,
			"containerId": task.Status.ContainerStatus.ContainerID,
		})
	}
	target.rememberSwarmRoutes(endpointID, routes)
	items := make([]map[string]any, 0, len(byID))
	for _, item := range byID {
		tasks := item["tasks"].([]map[string]any)
		sort.SliceStable(tasks, func(i, j int) bool {
			return toStr(tasks[i]["updatedAt"]) > toStr(tasks[j]["updatedAt"])
		})
		item["tasks"] = tasks
		items = append(items, item)
	}
	sort.Slice(items, func(i,j int) bool { return toStr(items[i]["name"]) < toStr(items[j]["name"]) })
	return map[string]any{"items": items}, nil
}
