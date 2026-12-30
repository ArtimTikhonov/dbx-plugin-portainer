package main

import (
	"strings"

	dbxpluginsdk "github.com/t8y2/dbx/plugins/sdk/go/dbx-plugin-sdk"
)

const swarmStackLabel = "com.docker.stack.namespace"
const swarmServiceNameLabel = "com.docker.swarm.service.name"
const swarmServiceIDLabel = "com.docker.swarm.service.id"

type managedStack struct {
	ID         int    `json:"Id"`
	Name       string `json:"Name"`
	Type       int    `json:"Type"`
	EndpointID int    `json:"EndpointId"`
	SwarmID    string `json:"SwarmId"`
	Status     int    `json:"Status"`
}

type swarmService struct {
	ID   string `json:"ID"`
	Spec struct {
		Name   string            `json:"Name"`
		Labels map[string]string `json:"Labels"`
	} `json:"Spec"`
}

type stackInventory struct {
	managed  map[string]managedStack
	services map[string]map[string]struct{}
	warning  string
}

// loadStackInventory reads authorized managed stacks and Swarm service labels.
// No environment variables, stack files, service specs, or other secrets are
// returned to the workbench.
func loadStackInventory(target *session, endpoint endpointInfo, containers []dockerContainer) stackInventory {
	inventory := stackInventory{managed: map[string]managedStack{}, services: map[string]map[string]struct{}{}}
	if endpoint.Platform != "docker" {
		return inventory
	}

	var managed []managedStack
	if err := target.getJSON("/api/stacks", nil, &managed, "Portainer stacks"); err != nil {
		inventory.warning = "Managed stacks unavailable: " + err.Message + ". Showing container and service labels."
	}

	servicesPath, pathErr := dockerProxyPathForType(endpoint.ID, endpoint.Type, "services")
	var services []swarmService
	servicesAvailable := pathErr == nil && target.getJSON(servicesPath, nil, &services, "Docker services") == nil

	// Portainer 1.x associates Swarm stacks with the Swarm ID, not just
	// the endpoint ID. Resolve it only when a matching endpoint ID is absent.
	var swarmID string
	for _, stack := range managed {
		if stack.Type != 1 || stack.EndpointID == endpoint.ID || stack.SwarmID == "" {
			continue
		}
		infoPath, err := dockerProxyPathForType(endpoint.ID, endpoint.Type, "info")
		if err == nil {
			var info struct {
				Swarm struct {
					Cluster struct {
						ID string `json:"ID"`
					} `json:"Cluster"`
				} `json:"Swarm"`
			}
			if target.getJSON(infoPath, nil, &info, "Docker info") == nil {
				swarmID = info.Swarm.Cluster.ID
			}
		}
		break
	}

	swarmExpected := false
	for _, stack := range managed {
		if stack.EndpointID != endpoint.ID && !(stack.Type == 1 && swarmID != "" && stack.SwarmID == swarmID) {
			continue
		}
		name := strings.TrimSpace(stack.Name)
		if name == "" || name == noStackName || stack.Type == 3 {
			continue
		}
		inventory.managed[name] = stack
		swarmExpected = swarmExpected || stack.Type == 1
	}

	byID := map[string]swarmService{}
	byName := map[string]swarmService{}
	for _, service := range services {
		stack := strings.TrimSpace(service.Spec.Labels[swarmStackLabel])
		name := strings.TrimSpace(service.Spec.Name)
		if stack == "" || name == "" {
			continue
		}
		if inventory.services[stack] == nil {
			inventory.services[stack] = map[string]struct{}{}
		}
		inventory.services[stack][name] = struct{}{}
		if service.ID != "" {
			byID[service.ID] = service
		}
		byName[name] = service
	}
	for i := range containers {
		container := &containers[i]
		serviceID := container.Labels[swarmServiceIDLabel]
		serviceName := container.Labels[swarmServiceNameLabel]
		swarmExpected = swarmExpected || serviceID != "" || serviceName != "" || container.Labels[swarmStackLabel] != ""
		service, found := byID[serviceID]
		if !found && serviceName != "" {
			service, found = byName[serviceName]
		}
		if !found {
			continue
		}
		if container.Labels == nil {
			container.Labels = map[string]string{}
		}
		if container.stackName() == "" {
			container.Labels[swarmStackLabel] = service.Spec.Labels[swarmStackLabel]
		}
		if serviceName == "" {
			container.Labels[swarmServiceNameLabel] = service.Spec.Name
		}
	}
	if swarmExpected && !servicesAvailable {
		if inventory.warning != "" {
			inventory.warning += " "
		}
		inventory.warning += "Swarm services unavailable; some stack memberships may be incomplete."
	}
	return inventory
}

func stackContainerGroup(container dockerContainer) string {
	if name := container.stackName(); name != "" {
		return name
	}
	return noStackName
}

// stackContainersForEndpoint shares inventory enrichment between stack views.
func stackContainersForEndpoint(target *session, endpointID int, values map[string]any) ([]dockerContainer, endpointInfo, stackInventory, *dbxpluginsdk.PluginError) {
	containers, endpoint, err := listContainers(target, endpointID, map[string]any{"all": true})
	if err != nil {
		return nil, endpoint, stackInventory{}, err
	}
	containers = applyNamespaceFilter(containers, values, endpoint.Platform == "kubernetes")
	inventory := loadStackInventory(target, endpoint, containers)
	return containers, endpoint, inventory, nil
}
