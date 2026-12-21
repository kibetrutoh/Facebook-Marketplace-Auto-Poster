package utils

import (
	"context"
	"net/http"
	"net/http/httptest"
	"sync/atomic"
	"testing"
	"time"
)

func TestConnectivityMonitorWaitsOfflineAndResumesWhenOnline(t *testing.T) {
	var online atomic.Bool
	monitor := newConnectivityMonitor(func(context.Context) bool {
		return online.Load()
	}, 5*time.Millisecond)
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	done := make(chan bool, 1)
	go func() {
		done <- monitor.wait(ctx)
	}()

	select {
	case <-done:
		t.Fatal("monitor resumed while offline")
	case <-time.After(30 * time.Millisecond):
	}

	online.Store(true)
	select {
	case resumed := <-done:
		if !resumed {
			t.Fatal("monitor wait was cancelled instead of resumed")
		}
	case <-time.After(time.Second):
		t.Fatal("monitor did not resume after reconnection")
	}
}

func TestConnectivityMonitorConfirmsTransportFailureImmediately(t *testing.T) {
	monitor := newConnectivityMonitor(func(context.Context) bool { return false }, time.Second)
	monitor.known = true
	monitor.online = true

	monitor.sample(context.Background(), false)
	if !monitor.isOnline() {
		t.Fatal("one periodic failure should not mark the connection offline")
	}

	monitor.checkNow()
	if monitor.isOnline() {
		t.Fatal("a confirmed transport failure should mark the connection offline")
	}
}

func TestProbeInternetReachableAcceptsAnyReachableOrigin(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/blocked":
			w.WriteHeader(http.StatusForbidden)
		case "/ok":
			w.WriteHeader(http.StatusNoContent)
		}
	}))
	defer server.Close()

	client := server.Client()
	ctx, cancel := context.WithTimeout(context.Background(), time.Second)
	defer cancel()
	if !probeInternetReachable(ctx, client, []connectivityEndpoint{
		{server.URL + "/blocked", http.StatusNoContent},
		{server.URL + "/ok", http.StatusNoContent},
	}) {
		t.Fatal("a reachable endpoint was not recognized")
	}

	if probeInternetReachable(ctx, client, []connectivityEndpoint{
		{server.URL + "/blocked", http.StatusNoContent},
	}) {
		t.Fatal("an endpoint with an unexpected status was recognized")
	}
}
