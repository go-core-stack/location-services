// Copyright © 2026 Prabhjot Singh Sethi, All Rights reserved
// Author: Prabhjot Singh Sethi <prabhjot.sethi@gmail.com>

package ipinfo

import (
	"context"
	"net/http"
	"net/http/httptest"
	"sync/atomic"
	"testing"
	"time"
)

// newTestServer starts an httptest server running handler and returns
// a client pointed at it, along with a counter of requests received
func newTestServer(t *testing.T, handler http.HandlerFunc, opts ...Option) (*IPInfoClient, *atomic.Int32) {
	t.Helper()
	calls := &atomic.Int32{}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		calls.Add(1)
		handler(w, r)
	}))
	t.Cleanup(srv.Close)
	opts = append([]Option{WithEndpoint(srv.URL)}, opts...)
	return NewClient(opts...), calls
}

func Test_IPInfoClient_Success(t *testing.T) {
	for _, ip := range []string{"8.8.8.8", "2001:4860:4860::8888"} {
		t.Run(ip, func(t *testing.T) {
			client, _ := newTestServer(t, func(w http.ResponseWriter, r *http.Request) {
				if r.URL.Path != "/"+ip {
					t.Errorf("unexpected path %q", r.URL.Path)
				}
				w.Header().Set("Content-Type", "application/json")
				_, _ = w.Write([]byte(`{"ip":"` + ip + `","city":"Mountain View","region":"California","country":"US","loc":"37.4056,-122.0775","postal":"94043"}`))
			})
			data, err := client.GetIPInfo(context.Background(), ip)
			if err != nil {
				t.Fatalf("unexpected error: %s", err)
			}
			if data.IP != ip || data.Country != "US" || data.City != "Mountain View" {
				t.Errorf("unexpected response: %+v", data)
			}
			if data.Latitude != 37.4056 || data.Longitude != -122.0775 {
				t.Errorf("loc not parsed: %+v", data)
			}
		})
	}
}

func Test_IPInfoClient_Non200(t *testing.T) {
	for _, code := range []int{http.StatusTooManyRequests, http.StatusInternalServerError, http.StatusNotFound} {
		t.Run(http.StatusText(code), func(t *testing.T) {
			client, _ := newTestServer(t, func(w http.ResponseWriter, r *http.Request) {
				http.Error(w, "nope", code)
			})
			data, err := client.GetIPInfo(context.Background(), "8.8.8.8")
			if err == nil {
				t.Fatalf("expected error, got %+v", data)
			}
		})
	}
}

func Test_IPInfoClient_DecodeError(t *testing.T) {
	client, _ := newTestServer(t, func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte(`{not json`))
	})
	if _, err := client.GetIPInfo(context.Background(), "8.8.8.8"); err == nil {
		t.Fatal("expected decode error")
	}
}

func Test_IPInfoClient_ContextCanceled(t *testing.T) {
	release := make(chan struct{})
	client, _ := newTestServer(t, func(w http.ResponseWriter, r *http.Request) {
		select {
		case <-r.Context().Done():
		case <-release:
		}
	})
	defer close(release)

	ctx, cancel := context.WithTimeout(context.Background(), 50*time.Millisecond)
	defer cancel()
	start := time.Now()
	if _, err := client.GetIPInfo(ctx, "8.8.8.8"); err == nil {
		t.Fatal("expected error on context timeout")
	}
	if elapsed := time.Since(start); elapsed > 2*time.Second {
		t.Errorf("request was not bounded by context, took %s", elapsed)
	}
}

func Test_IPInfoClient_DefaultTimeout(t *testing.T) {
	c := NewClient()
	if c.client.Timeout != DefaultTimeout {
		t.Errorf("expected default timeout %s, got %s", DefaultTimeout, c.client.Timeout)
	}
	if c.endpoint != DefaultEndpoint {
		t.Errorf("expected default endpoint %s, got %s", DefaultEndpoint, c.endpoint)
	}
}

func Test_IPInfoClient_RejectedWithoutRequest(t *testing.T) {
	for _, ip := range []string{"192.168.0.1", "10.0.0.1", "fd00::1", "demo.invalid", ""} {
		t.Run(ip, func(t *testing.T) {
			client, calls := newTestServer(t, func(w http.ResponseWriter, r *http.Request) {
				_, _ = w.Write([]byte(`{}`))
			})
			if _, err := client.GetIPInfo(context.Background(), ip); err == nil {
				t.Errorf("expected error for %q", ip)
			}
			if n := calls.Load(); n != 0 {
				t.Errorf("expected no upstream request for %q, got %d", ip, n)
			}
		})
	}
}
