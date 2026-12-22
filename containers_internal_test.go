package main

import (
	"errors"
	"slices"
	"testing"
	"time"

	"github.com/moby/moby/api/types/container"
)

func TestContainersAdd(t *testing.T) {
	t.Parallel()

	now := time.Now()
	current := Container{Changed: now, Status: container.Starting, Name: testName}

	tests := map[string]struct {
		added Container
		want  container.HealthStatus
	}{
		"newer state replaces the current state": {
			added: Container{Changed: now.Add(time.Second), Status: container.Healthy, Name: testName},
			want:  container.Healthy,
		},
		"older state is ignored": {
			added: Container{Changed: now.Add(-time.Second), Status: container.Unhealthy, Name: testName},
			want:  container.Starting,
		},
	}

	for name, test := range tests {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			containers := Containers{}
			containers.Add("id", current)
			containers.Add("id", test.added)

			if got := containers["id"].Status; got != test.want {
				t.Errorf("got status %q, want %q", got, test.want)
			}
		})
	}
}

func TestContainersStatus(t *testing.T) {
	t.Parallel()

	tests := map[string]struct {
		statuses      map[string]container.HealthStatus
		healthy       bool
		nonHealthy    []string
		unhealthy     []string
		wantUnhealthy error
	}{
		"no containers": {
			healthy: true,
		},
		"healthy or without a health check": {
			statuses: map[string]container.HealthStatus{"a": container.Healthy, "b": container.NoHealthcheck},
			healthy:  true,
		},
		"one is starting": {
			statuses:   map[string]container.HealthStatus{"a": container.Healthy, "b": container.Starting},
			nonHealthy: []string{"b"},
		},
		"one is unhealthy": {
			statuses:      map[string]container.HealthStatus{"a": container.Starting, "b": container.Unhealthy},
			nonHealthy:    []string{"a", "b"},
			unhealthy:     []string{"b"},
			wantUnhealthy: errUnhealthy,
		},
	}

	for name, test := range tests {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			containers := Containers{}
			for name, status := range test.statuses {
				containers.Add(name, Container{Changed: time.Now(), Status: status, Name: name})
			}

			if got := containers.Healthy(); got != test.healthy {
				t.Errorf("Healthy: got %t, want %t", got, test.healthy)
			}

			if got := slices.Sorted(slices.Values(containers.NonHealtyContainers())); !slices.Equal(got, test.nonHealthy) {
				t.Errorf("NonHealtyContainers: got %v, want %v", got, test.nonHealthy)
			}

			if got := containers.UnhealtyContainers(); !slices.Equal(got, test.unhealthy) {
				t.Errorf("UnhealtyContainers: got %v, want %v", got, test.unhealthy)
			}

			err := containers.Unhealthy()
			if !errors.Is(err, test.wantUnhealthy) {
				t.Errorf("Unhealthy: got %v, want %v", err, test.wantUnhealthy)
			}
		})
	}
}
