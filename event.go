package main

import (
	"context"
	"fmt"
	"strconv"
	"strings"
	"time"

	"github.com/moby/moby/api/types/container"
	"github.com/moby/moby/client"
)

type Error string

func (e Error) Error() string {
	return string(e)
}

const (
	errTimeout   Error = "timeout while waiting for containers to be healthy"
	errUnhealthy Error = "containers are unhealthy"
)

func listen(containers Containers, since time.Time, timeout time.Duration, failOnUnhealthy bool) (bool, error) {
	cli, err := client.New(client.FromEnv)
	if err != nil {
		return false, fmt.Errorf("creating Docker client: %w", err)
	}

	filter := client.Filters{}
	filter.Add("type", "container")
	filter.Add("event", "health_status")

	for id := range containers {
		filter.Add("container", id)
	}

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	stream := cli.Events(ctx, client.EventsListOptions{
		Filters: filter,
		Since:   strconv.FormatInt(since.Unix(), 10),
	})

	timeoutChan := time.After(timeout)

	for {
		select {
		case err := <-stream.Err:
			return false, err
		case msg := <-stream.Messages:
			ctr := Container{
				Status:  container.HealthStatus(string(msg.Action)[15:]),
				Changed: time.Unix(msg.Time, msg.TimeNano),
				Name:    containers[msg.Actor.ID].Name,
			}

			containers.Add(msg.Actor.ID, ctr)

			if containers.Healthy() {
				return true, nil
			}

			err := containers.Unhealthy()
			if err != nil && failOnUnhealthy {
				return false, err
			}
		case <-timeoutChan:
			return false, fmt.Errorf(
				"%w (%s): %s",
				errTimeout,
				timeout,
				strings.Join(containers.NonHealtyContainers(), ", "),
			)
		}
	}
}
