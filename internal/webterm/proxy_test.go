package webterm

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/coder/websocket"
)

func TestTrustedLoopbackProxy(t *testing.T) {
	const origin = "https://portfolio.example"
	fw := newFakeWorker(t, echoHandler)
	ts, server := newTestServer(t, fw.socket, func(c *Config) {
		c.Origin = origin
		c.TrustLoopbackProxy = true
		c.MaxPerSource = 1
		c.AttemptsPerMinute = 2
	})

	for _, test := range []struct {
		name       string
		connection string
		addresses  []string
	}{
		{name: "untrusted peer", connection: "192.0.2.2:12345", addresses: []string{"192.0.2.10"}},
		{name: "missing header", connection: "127.0.0.1:12345"},
		{name: "invalid address", connection: "127.0.0.1:12345", addresses: []string{"not-an-ip"}},
		{name: "port suffix", connection: "127.0.0.1:12345", addresses: []string{"192.0.2.10:12345"}},
		{name: "address list", connection: "127.0.0.1:12345", addresses: []string{"192.0.2.10, 192.0.2.11"}},
		{name: "multiple headers", connection: "127.0.0.1:12345", addresses: []string{"192.0.2.10", "192.0.2.11"}},
	} {
		t.Run(test.name, func(t *testing.T) {
			req := httptest.NewRequest(http.MethodGet, "/ws", nil)
			req.RemoteAddr = test.connection
			req.Header.Set("Origin", origin)
			req.Header.Set("Sec-WebSocket-Protocol", Subprotocol)
			req.Header.Set("X-Forwarded-For", "192.0.2.10")
			for _, address := range test.addresses {
				req.Header.Add("X-Real-IP", address)
			}
			rec := httptest.NewRecorder()
			server.ServeHTTP(rec, req)
			if rec.Code != http.StatusForbidden {
				t.Fatalf("expected 403, got %d", rec.Code)
			}
		})
	}
	for _, origins := range [][]string{
		{"http://portfolio.example"},
		{"https://portfolio.example:8443"},
		{"https://other.example"},
		{origin + "/"},
		{origin + "?"},
		{origin + "#"},
		{origin, "https://other.example"},
	} {
		status := upgradeStatus(t, ts, func(r *http.Request) {
			r.Header["Origin"] = origins
			r.Header.Set("X-Real-IP", "192.0.2.10")
		})
		if status != http.StatusForbidden {
			t.Fatalf("origin %q: expected 403, got %d", origins, status)
		}
	}

	resp, err := http.Get(ts.URL)
	if err != nil {
		t.Fatal(err)
	}
	resp.Body.Close()
	csp := resp.Header.Get("Content-Security-Policy")
	if !strings.Contains(csp, "wss://portfolio.example:443") || strings.Contains(csp, "localhost") {
		t.Fatalf("unexpected CSP: %s", csp)
	}

	dial := func(ip string) *websocket.Conn {
		t.Helper()
		ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		conn, _, err := websocket.Dial(ctx, wsURL(ts), &websocket.DialOptions{
			Subprotocols: []string{Subprotocol},
			HTTPHeader:   http.Header{"Origin": {origin}, "X-Real-Ip": {ip}},
		})
		if err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { conn.CloseNow() })
		return conn
	}
	open := func(ip string) {
		t.Helper()
		conn := dial(ip)
		sendJSON(t, conn, openMessage{Type: "open", Version: ProtocolVersion, Term: TerminalType, Rows: 24, Cols: 80})
		if msg := readControl(t, conn); msg["type"] != "ready" {
			t.Fatalf("expected ready, got %v", msg)
		}
	}
	open("192.0.2.10")
	expectError(t, dial("::ffff:192.0.2.10"), codeBusy)
	open("2001:db8::10")
	status := upgradeStatus(t, ts, func(r *http.Request) {
		r.Header.Set("Origin", origin)
		r.Header.Set("X-Real-IP", "192.0.2.10")
	})
	if status != http.StatusTooManyRequests {
		t.Fatalf("expected 429 after exceeding the per-source attempt limit, got %d", status)
	}

	t.Run("requires public HTTPS and explicit trust", func(t *testing.T) {
		cfg := server.cfg
		cfg.TrustLoopbackProxy = false
		if _, err := New(cfg); err == nil {
			t.Fatal("public origin requires explicit loopback proxy trust")
		}
		cfg.TrustLoopbackProxy = true
		for _, invalid := range []string{"http://portfolio.example", "https://localhost", "https://portfolio.example;"} {
			cfg.Origin = invalid
			if _, err := New(cfg); err == nil {
				t.Fatalf("accepted origin %q in proxy mode", invalid)
			}
		}
	})
}

func TestDirectRequestsIgnoreProxyHeader(t *testing.T) {
	server := Server{}
	req := httptest.NewRequest(http.MethodGet, "/ws", nil)
	req.RemoteAddr = "127.0.0.1:12345"
	req.Header.Set("X-Real-IP", "192.0.2.10")
	if source, ok := server.requestSource(req); source != "127.0.0.1" || !ok {
		t.Fatalf("expected direct peer address, got %q", source)
	}
}

func TestAttemptLimiterBoundsTrackedSources(t *testing.T) {
	now := time.Date(2026, 1, 1, 12, 0, 0, 0, time.UTC)
	limiter := newAttemptLimiter(2, func() time.Time { return now })
	limiter.maxHosts = 2
	if !limiter.allow("192.0.2.10") || !limiter.allow("192.0.2.11") {
		t.Fatal("new sources should be allowed up to the tracking limit")
	}
	if limiter.allow("192.0.2.12") || len(limiter.buckets) != 2 {
		t.Fatal("an over-capacity source should not get a bucket")
	}
	if !limiter.allow("192.0.2.10") || limiter.allow("192.0.2.10") {
		t.Fatal("tracked sources retain their own attempt limits")
	}
	now = now.Add(time.Minute)
	if !limiter.allow("192.0.2.12") || len(limiter.buckets) != 1 {
		t.Fatal("inactive buckets should expire after one minute")
	}
}
