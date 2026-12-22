package main

import (
	"context"
	"flag"
	"fmt"
	"os"
	"strings"
	"time"

	"github.com/moby/moby/api/types/container"
	"github.com/moby/moby/client"
)

func main() {
	since := time.Now()

	flag.Usage = func() {
		fmt.Fprintf(flag.CommandLine.Output(), "usage: %s [flags] [container_id_or_name ...]\n\nflags:\n", os.Args[0])
		flag.PrintDefaults()
	}

	failOnUnhealthy := flag.Bool("fail-on-unhealthy", false, "fail on unhealthy")
	timeout := flag.Duration("timeout", time.Hour, "timeout after waiting")

	flag.Parse()

	cli, err := client.New(client.FromEnv)
	if err != nil {
		fail(err)
	}

	containers := Containers{}

	for _, name := range flag.Args() {
		ID, ctr, err := containerInfo(name, cli, since)
		if err != nil {
			fail(err)
		}

		containers.Add(ID, *ctr)
	}

	if containers.Healthy() {
		os.Exit(0)
	}

	err = containers.Unhealthy()
	if err != nil && *failOnUnhealthy {
		fail(err)
	}

	_, err = listen(containers, since, *timeout, *failOnUnhealthy)
	if err != nil {
		fail(err)
	}
}

func containerInfo(containerID string, cli *client.Client, since time.Time) (string, *Container, error) {
	result, err := cli.ContainerInspect(context.Background(), containerID, client.ContainerInspectOptions{})
	if err != nil {
		return "", nil, fmt.Errorf("inspecting container: %w", err)
	}

	info := result.Container
	state := container.NoHealthcheck

	if info.State.Health != nil {
		state = info.State.Health.Status
	}

	ctr := &Container{
		Status:  state,
		Changed: since,
		Name:    strings.TrimLeft(info.Name, "/"),
	}

	return info.ID, ctr, nil
}

func fail(err error) {
	fmt.Fprintf(flag.CommandLine.Output(), "%s", err)
	os.Exit(1)
}
