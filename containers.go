package main

import (
	"fmt"
	"strings"
	"time"

	"github.com/moby/moby/api/types/container"
)

type Container struct {
	Changed time.Time
	Status  container.HealthStatus
	Name    string
}

type Containers map[string]Container

// Add a container to the list of monitored containers.
func (c *Containers) Add(containerID string, newContainer Container) {
	// Is container already in containers?
	existing, ok := (*c)[containerID]

	if !ok {
		(*c)[containerID] = newContainer

		return
	}

	// This is an old state (we know a newer state). Ignore and
	// return.
	if existing.Changed.After(newContainer.Changed) {
		return
	}

	// Remember the new state.
	(*c)[containerID] = newContainer
}

// Healthy if all containers are healthy.
func (c *Containers) Healthy() bool {
	for _, ctr := range *c {
		if ctr.Status != container.Healthy && ctr.Status != container.NoHealthcheck {
			return false
		}
	}

	return true
}

// Unhealthy if one of the containers get unhealthy.
func (c *Containers) Unhealthy() error {
	for _, ctr := range *c {
		if ctr.Status == container.Unhealthy {
			return fmt.Errorf(
				"%w: %s",
				errUnhealthy,
				strings.Join(c.UnhealtyContainers(), ", "),
			)
		}
	}

	return nil
}

// NonHealtyContainers returns a list of container names of containers that are not healthy (yet).
func (c *Containers) NonHealtyContainers() []string {
	var nonHealthy []string

	for _, ctr := range *c {
		if ctr.Status != container.Healthy && ctr.Status != container.NoHealthcheck {
			nonHealthy = append(nonHealthy, ctr.Name)
		}
	}

	return nonHealthy
}

// UnhealtyContainers returns a list of container names of containers that are not healthy (yet).
func (c *Containers) UnhealtyContainers() []string {
	var unhealthy []string

	for _, ctr := range *c {
		if ctr.Status == container.Unhealthy {
			unhealthy = append(unhealthy, ctr.Name)
		}
	}

	return unhealthy
}
