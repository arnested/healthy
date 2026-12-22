package main

import (
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/moby/moby/api/types/container"
	"github.com/moby/moby/client"
)

const (
	testID   = "0123456789ab"
	testName = "web"
)

// fakeDocker starts a server that answers like the Docker API, and
// returns the address of the server.
func fakeDocker(t *testing.T, pattern string, handler http.HandlerFunc) string {
	t.Helper()

	mux := http.NewServeMux()
	mux.HandleFunc("/_ping", func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Api-Version", client.MaxAPIVersion)
	})
	mux.HandleFunc(pattern, handler)

	server := httptest.NewServer(mux)
	t.Cleanup(server.Close)

	return "tcp://" + server.Listener.Addr().String()
}

// streamEvents answers with one event for each status. The stream stays
// open until the client closes it, unless closeStream is true.
func streamEvents(t *testing.T, since time.Time, statuses []container.HealthStatus, closeStream bool) http.HandlerFunc {
	t.Helper()

	return func(writer http.ResponseWriter, request *http.Request) {
		filters := request.URL.Query().Get("filters")
		for _, filter := range []string{"container", "health_status", testID} {
			if !strings.Contains(filters, `"`+filter+`"`) {
				t.Errorf("filter %q is missing in %q", filter, filters)
			}
		}

		writer.Header().Set("Content-Type", "application/json")

		for i, status := range statuses {
			changed := since.Add(time.Duration(i+1) * time.Second)
			_, _ = fmt.Fprintf(
				writer,
				`{"Type":"container","Action":"health_status: %s","Actor":{"ID":%q},"time":%d,"timeNano":%d}`,
				status, testID, changed.Unix(), changed.UnixNano(),
			)
		}

		_ = http.NewResponseController(writer).Flush()

		if !closeStream {
			<-request.Context().Done()
		}
	}
}

func TestContainerInfo(t *testing.T) {
	t.Parallel()

	tests := map[string]struct {
		state string
		want  container.HealthStatus
	}{
		"with a health check":    {state: `{"Health":{"Status":"starting"}}`, want: container.Starting},
		"without a health check": {state: `{}`, want: container.NoHealthcheck},
	}

	for name, test := range tests {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			host := fakeDocker(t, "/{version}/containers/web/json", func(w http.ResponseWriter, _ *http.Request) {
				w.Header().Set("Content-Type", "application/json")
				_, _ = fmt.Fprintf(w, `{"Id":%q,"Name":"/web","State":%s}`, testID, test.state)
			})

			cli, err := client.New(client.WithHost(host))
			if err != nil {
				t.Fatal(err)
			}

			since := time.Now()

			gotID, got, err := containerInfo(testName, cli, since)
			if err != nil {
				t.Fatal(err)
			}

			want := Container{Changed: since, Status: test.want, Name: testName}
			if gotID != testID || *got != want {
				t.Errorf("got %q %+v, want %q %+v", gotID, *got, testID, want)
			}
		})
	}
}

func TestContainerInfoNotFound(t *testing.T) {
	t.Parallel()

	host := fakeDocker(t, "/{version}/containers/web/json", http.NotFound)

	cli, err := client.New(client.WithHost(host))
	if err != nil {
		t.Fatal(err)
	}

	_, _, err = containerInfo(testName, cli, time.Now())
	if err == nil {
		t.Fatal("got no error for a container that does not exist")
	}
}

func TestListen(t *testing.T) {
	tests := map[string]struct {
		events          []container.HealthStatus
		closeStream     bool
		timeout         time.Duration
		failOnUnhealthy bool
		want            bool
		wantErr         error
	}{
		"becomes healthy": {
			events:          []container.HealthStatus{container.Healthy},
			timeout:         time.Minute,
			failOnUnhealthy: true,
			want:            true,
		},
		"unhealthy is a failure": {
			events:          []container.HealthStatus{container.Unhealthy},
			timeout:         time.Minute,
			failOnUnhealthy: true,
			wantErr:         errUnhealthy,
		},
		"recovers from unhealthy": {
			events:  []container.HealthStatus{container.Unhealthy, container.Healthy},
			timeout: time.Minute,
			want:    true,
		},
		"timeout": {
			timeout: 50 * time.Millisecond,
			wantErr: errTimeout,
		},
		"stream ends": {
			closeStream: true,
			timeout:     time.Minute,
			wantErr:     io.EOF,
		},
	}

	for name, test := range tests {
		t.Run(name, func(t *testing.T) {
			since := time.Now()

			handler := streamEvents(t, since, test.events, test.closeStream)
			t.Setenv("DOCKER_HOST", fakeDocker(t, "/{version}/events", handler))
			t.Setenv("DOCKER_API_VERSION", "")
			t.Setenv("DOCKER_CERT_PATH", "")

			containers := Containers{testID: {Changed: since, Status: container.Starting, Name: testName}}

			got, err := listen(containers, since, test.timeout, test.failOnUnhealthy)
			if got != test.want || !errors.Is(err, test.wantErr) {
				t.Errorf("got %t and error %v, want %t and error %v", got, err, test.want, test.wantErr)
			}

			if name := containers[testID].Name; name != testName {
				t.Errorf("got container name %q, want %q", name, testName)
			}
		})
	}
}
