package utils

import (
	"context"
	"net"
	"net/http"
	"sync"
	"time"

	"github.com/go-rod/rod"
)

const (
	connectivityCheckInterval    = 3 * time.Second
	connectivityLogInterval      = 5 * time.Second
	connectivityLogCheckInterval = time.Second
)

type connectivityEndpoint struct {
	url    string
	status int
}

type listingAttemptError struct {
	err       error
	retrySafe bool
}

func (e *listingAttemptError) Error() string {
	return e.err.Error()
}

func (e *listingAttemptError) Unwrap() error {
	return e.err
}

// IsSafeToRetryListing reports whether an interrupted listing has not reached
// the publish action and can be restarted without risking a duplicate post.
func IsSafeToRetryListing(err error) bool {
	attemptErr, ok := err.(*listingAttemptError)
	return ok && attemptErr.retrySafe
}

type connectivityMonitor struct {
	probe    func(context.Context) bool
	interval time.Duration

	startOnce      sync.Once
	checkMu        sync.Mutex
	mu             sync.Mutex
	known          bool
	online         bool
	failures       int
	offlineAt      time.Time
	lastOfflineLog time.Time
	changed        chan struct{}
}

var internetMonitor = newConnectivityMonitor(internetReachable, connectivityCheckInterval)

func newConnectivityMonitor(probe func(context.Context) bool, interval time.Duration) *connectivityMonitor {
	return &connectivityMonitor{
		probe:    probe,
		interval: interval,
		changed:  make(chan struct{}),
	}
}

// StartConnectivityMonitor begins periodic internet reachability checks.
func StartConnectivityMonitor() {
	internetMonitor.start(context.Background())
}

// WaitForInternet blocks at posting checkpoints until the monitor confirms
// that at least one independent internet origin is reachable. It reports
// whether it waited through an offline period.
func WaitForInternet() bool {
	return internetMonitor.wait(context.Background())
}

func (m *connectivityMonitor) wait(ctx context.Context) bool {
	m.start(ctx)
	waitedOffline := false
	for {
		m.mu.Lock()
		if m.known && m.online {
			m.mu.Unlock()
			return waitedOffline
		}
		if m.known && !m.online {
			waitedOffline = true
		}
		changed := m.changed
		m.mu.Unlock()
		select {
		case <-ctx.Done():
			return false
		case <-changed:
		}
	}
}

func (m *connectivityMonitor) start(ctx context.Context) {
	m.startOnce.Do(func() {
		go m.run(ctx)
	})
}

func (m *connectivityMonitor) run(ctx context.Context) {
	go m.logOfflineDuration(ctx)
	ticker := time.NewTicker(m.interval)
	defer ticker.Stop()

	for {
		m.sample(ctx, false)
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
		}
	}
}

func (m *connectivityMonitor) logOfflineDuration(ctx context.Context) {
	ticker := time.NewTicker(connectivityLogCheckInterval)
	defer ticker.Stop()

	for {
		select {
		case <-ctx.Done():
			return
		case now := <-ticker.C:
			m.mu.Lock()
			if m.known && !m.online {
				offlineFor := now.Sub(m.offlineAt).Round(time.Second)
				if terminalStatusEnabled() {
					status := time.Now().Format(time.Kitchen) +
						" WARN marketplace: INTERNET STILL DISCONNECTED OFFLINE_FOR=" + offlineFor.String()
					if err := setTerminalStatus(status); err != nil {
						Logger.Error("FAILED TO UPDATE INTERNET STATUS", "ERR", err)
					}
				} else if now.Sub(m.lastOfflineLog) >= connectivityLogInterval {
					Logger.Warn("INTERNET STILL DISCONNECTED", "OFFLINE_FOR", offlineFor)
					m.lastOfflineLog = now
				}
			}
			m.mu.Unlock()
		}
	}
}

func (m *connectivityMonitor) sample(ctx context.Context, confirmLoss bool) {
	m.checkMu.Lock()
	defer m.checkMu.Unlock()

	if ctx.Err() != nil {
		return
	}
	online := m.probe(ctx)
	if ctx.Err() != nil {
		return
	}

	now := time.Now()
	m.mu.Lock()
	defer m.mu.Unlock()

	if online {
		m.failures = 0
	} else {
		m.failures++
		if !confirmLoss && m.known && m.online && m.failures < 2 {
			return
		}
	}

	if m.known && m.online == online {
		return
	}

	wasOffline := m.known && !m.online
	m.known, m.online = true, online
	close(m.changed)
	m.changed = make(chan struct{})

	if online {
		if wasOffline {
			if err := setTerminalStatus(""); err != nil {
				Logger.Error("FAILED TO CLEAR INTERNET STATUS", "ERR", err)
			}
			Logger.Info("INTERNET CONNECTION RESTORED. RESUMING POSTING.", "OFFLINE_FOR", now.Sub(m.offlineAt).Round(time.Second))
		} else {
			Logger.Info("INTERNET CONNECTION AVAILABLE")
		}
		return
	}

	m.offlineAt = now
	m.lastOfflineLog = now
	if terminalStatusEnabled() {
		status := time.Now().Format(time.Kitchen) + " WARN marketplace: INTERNET STILL DISCONNECTED OFFLINE_FOR=0s"
		if err := setTerminalStatus(status); err != nil {
			Logger.Error("FAILED TO SHOW INTERNET STATUS", "ERR", err)
		}
	} else {
		Logger.Warn("INTERNET CONNECTION LOST. POSTING PAUSED UNTIL RECONNECTED.")
	}
}

func (m *connectivityMonitor) checkNow() {
	m.sample(context.Background(), true)
}

func (m *connectivityMonitor) isOnline() bool {
	m.mu.Lock()
	defer m.mu.Unlock()
	return m.known && m.online
}

func navigateWithReconnect(page *rod.Page, target string) error {
	for {
		WaitForInternet()
		if err := page.Navigate(target); err != nil {
			if !retryNavigationAfterConnectionError(err) {
				return err
			}
			continue
		}
		if err := page.WaitLoad(); err != nil {
			if !retryNavigationAfterConnectionError(err) {
				return err
			}
			continue
		}
		return nil
	}
}

func retryNavigationAfterConnectionError(err error) bool {
	if !ResumeAfterConnectionError(err) {
		return false
	}
	Logger.Info("RETRYING BROWSER NAVIGATION AFTER RECONNECTION")
	return true
}

// ResumeAfterConnectionError waits for reconnection only when a fresh
// connectivity probe confirms that the browser error coincided with an outage.
func ResumeAfterConnectionError(err error) bool {
	internetMonitor.checkNow()
	if internetMonitor.isOnline() {
		return false
	}
	Logger.Warn("BROWSER WORK INTERRUPTED WHILE OFFLINE. PAUSING UNTIL RECONNECTED.", "ERR", err)
	WaitForInternet()
	return true
}

func internetReachable(ctx context.Context) bool {
	ctx, cancel := context.WithTimeout(ctx, 3*time.Second)
	defer cancel()

	transport := &http.Transport{
		Proxy:                 http.ProxyFromEnvironment,
		DisableKeepAlives:     true,
		DialContext:           (&net.Dialer{Timeout: 2 * time.Second}).DialContext,
		TLSHandshakeTimeout:   2 * time.Second,
		ResponseHeaderTimeout: 2 * time.Second,
		ForceAttemptHTTP2:     true,
	}
	defer transport.CloseIdleConnections()

	client := &http.Client{
		Transport: transport,
		Timeout:   3 * time.Second,
		CheckRedirect: func(*http.Request, []*http.Request) error {
			return http.ErrUseLastResponse
		},
	}
	return probeInternetReachable(ctx, client, []connectivityEndpoint{
		{"https://www.facebook.com/robots.txt", 0},
		{"https://www.gstatic.com/generate_204", http.StatusNoContent},
		{"https://cp.cloudflare.com/generate_204", http.StatusNoContent},
	})
}

func probeInternetReachable(ctx context.Context, client *http.Client, endpoints []connectivityEndpoint) bool {
	ctx, cancel := context.WithCancel(ctx)
	defer cancel()

	results := make(chan bool, len(endpoints))
	for _, endpoint := range endpoints {
		go func(endpoint connectivityEndpoint) {
			request, err := http.NewRequestWithContext(ctx, http.MethodGet, endpoint.url, nil)
			if err != nil {
				results <- false
				return
			}
			request.Header.Set("Cache-Control", "no-cache")
			response, err := client.Do(request)
			if response != nil {
				defer response.Body.Close()
			}
			reachable := err == nil && response != nil &&
				(response.StatusCode == endpoint.status || endpoint.status == 0 &&
					response.StatusCode >= 200 && response.StatusCode <= 599)
			results <- reachable
		}(endpoint)
	}

	for range endpoints {
		select {
		case <-ctx.Done():
			return false
		case reachable := <-results:
			if reachable {
				return true
			}
		}
	}
	return false
}
