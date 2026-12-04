package webterm

import (
	"context"
	"image/png"
	"io"
	"net"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/MKmasterg/ssh-portfolio-public/internal/session"
	"github.com/coder/websocket"
)

func TestConfigValidation(t *testing.T) {
	valid := Config{
		SSHAddress: "127.0.0.1:2222", HostKey: "/tmp/host.pub",
		Origin:  "http://127.0.0.1:8080",
		SSHHost: "127.0.0.1",
		SSHPort: 2222,
	}

	t.Run("defaults", func(t *testing.T) {
		c := valid
		c.applyDefaults()
		if c.MaxSessions != 2 || c.MaxPerSource != 2 || c.AttemptsPerMinute != 30 {
			t.Fatalf("unexpected limits: %+v", c)
		}
		if c.OutputWindow != defaultOutputWindow || c.SSHPort != 2222 {
			t.Fatalf("unexpected defaults: %+v", c)
		}
	})

	t.Run("missing SSH address", func(t *testing.T) {
		c := valid
		c.SSHAddress = ""
		c.applyDefaults()
		if err := c.validate(); err == nil {
			t.Fatal("expected error for missing SSH address")
		}
	})

	t.Run("invalid max sessions", func(t *testing.T) {
		for _, v := range []int{0, -1, 129} {
			c := valid
			c.applyDefaults()
			c.MaxSessions = v
			if err := c.validate(); err == nil {
				t.Fatalf("expected error for max sessions %d", v)
			}
		}
	})

	t.Run("invalid per source", func(t *testing.T) {
		c := valid
		c.applyDefaults()
		c.MaxSessions = 4
		c.MaxPerSource = 5
		if err := c.validate(); err == nil {
			t.Fatal("expected error when per-source > max sessions")
		}
	})

	t.Run("invalid attempts", func(t *testing.T) {
		c := valid
		c.applyDefaults()
		c.AttemptsPerMinute = 0
		if err := c.validate(); err == nil {
			t.Fatal("expected error for attempts 0")
		}
	})

	t.Run("invalid output window", func(t *testing.T) {
		c := valid
		c.applyDefaults()
		c.OutputWindow = 100
		if err := c.validate(); err == nil {
			t.Fatal("expected error for output window below 16 KiB")
		}
	})

	t.Run("invalid SSH host", func(t *testing.T) {
		c := valid
		c.applyDefaults()
		c.SSHHost = "host with spaces"
		if err := c.validate(); err == nil {
			t.Fatal("expected error for SSH host with whitespace")
		}
	})

	t.Run("invalid SSH port", func(t *testing.T) {
		c := valid
		c.applyDefaults()
		c.SSHPort = 70000
		if err := c.validate(); err == nil {
			t.Fatal("expected error for SSH port out of range")
		}
	})
}

func TestNewRejectsHostKeyErrors(t *testing.T) {
	dir := t.TempDir()
	cfg := Config{
		SSHAddress: "127.0.0.1:2222",
		Origin:     "http://127.0.0.1:8080",
		SSHHost:    "127.0.0.1",
	}

	cfg.HostKey = filepath.Join(dir, "missing.pub")
	if _, err := New(cfg); err == nil {
		t.Fatal("expected an error for a missing host key")
	}

	cfg.HostKey = filepath.Join(dir, "invalid.pub")
	if err := os.WriteFile(cfg.HostKey, []byte("not a key"), 0600); err != nil {
		t.Fatal(err)
	}
	if _, err := New(cfg); err == nil {
		t.Fatal("expected an error for an invalid host key")
	}
}

func TestStaticAndIndex(t *testing.T) {
	ts, _ := newTestServer(t, filepath.Join(t.TempDir(), "worker.sock"), nil)

	t.Run("index page", func(t *testing.T) {
		resp, err := http.Get(ts.URL + "/")
		if err != nil {
			t.Fatal(err)
		}
		defer resp.Body.Close()
		if resp.StatusCode != http.StatusOK {
			t.Fatalf("expected 200, got %d", resp.StatusCode)
		}
		if !strings.HasPrefix(resp.Header.Get("Content-Type"), "text/html") {
			t.Fatalf("unexpected content type: %s", resp.Header.Get("Content-Type"))
		}
		if resp.Header.Get("Content-Security-Policy") == "" {
			t.Fatal("missing CSP header")
		}
		if resp.Header.Get("X-Frame-Options") != "DENY" {
			t.Fatal("missing X-Frame-Options DENY")
		}
		body, _ := io.ReadAll(resp.Body)
		s := string(body)
		if !strings.Contains(s, Subprotocol) || !strings.Contains(s, `data-ssh-command="ssh -p 2222 127.0.0.1"`) {
			t.Fatalf("index body missing expected config tokens: %s", s)
		}
		if !strings.Contains(s, `<link rel="icon" href="/favicon.png" type="image/png"`) {
			t.Fatal("index page does not link to the favicon")
		}
	})

	t.Run("head method", func(t *testing.T) {
		resp, err := http.Head(ts.URL + "/")
		if err != nil {
			t.Fatal(err)
		}
		defer resp.Body.Close()
		if resp.StatusCode != http.StatusOK {
			t.Fatalf("expected 200, got %d", resp.StatusCode)
		}
	})

	t.Run("method not allowed", func(t *testing.T) {
		resp, err := http.Post(ts.URL+"/", "text/plain", strings.NewReader("hi"))
		if err != nil {
			t.Fatal(err)
		}
		defer resp.Body.Close()
		if resp.StatusCode != http.StatusMethodNotAllowed {
			t.Fatalf("expected 405, got %d", resp.StatusCode)
		}
	})

	t.Run("app.js asset", func(t *testing.T) {
		resp, err := http.Get(ts.URL + "/app.js")
		if err != nil {
			t.Fatal(err)
		}
		defer resp.Body.Close()
		if resp.StatusCode != http.StatusOK {
			t.Fatalf("expected 200, got %d", resp.StatusCode)
		}
		if !strings.HasPrefix(resp.Header.Get("Content-Type"), "text/javascript") {
			t.Fatalf("unexpected content type: %s", resp.Header.Get("Content-Type"))
		}
	})

	t.Run("app.css asset", func(t *testing.T) {
		resp, err := http.Get(ts.URL + "/app.css")
		if err != nil {
			t.Fatal(err)
		}
		defer resp.Body.Close()
		if resp.StatusCode != http.StatusOK {
			t.Fatalf("expected 200, got %d", resp.StatusCode)
		}
		if !strings.HasPrefix(resp.Header.Get("Content-Type"), "text/css") {
			t.Fatalf("unexpected content type: %s", resp.Header.Get("Content-Type"))
		}
	})

	t.Run("favicon asset", func(t *testing.T) {
		resp, err := http.Get(ts.URL + "/favicon.png")
		if err != nil {
			t.Fatal(err)
		}
		defer resp.Body.Close()
		if resp.StatusCode != http.StatusOK || resp.Header.Get("Content-Type") != "image/png" {
			t.Fatalf("expected a PNG favicon, got %d (%s)", resp.StatusCode, resp.Header.Get("Content-Type"))
		}
		icon, err := png.DecodeConfig(resp.Body)
		if err != nil {
			t.Fatal(err)
		}
		if icon.Width != 256 || icon.Height != 256 {
			t.Fatalf("expected a 256×256 favicon, got %d×%d", icon.Width, icon.Height)
		}
	})

	t.Run("not found", func(t *testing.T) {
		resp, err := http.Get(ts.URL + "/nonexistent")
		if err != nil {
			t.Fatal(err)
		}
		defer resp.Body.Close()
		if resp.StatusCode != http.StatusNotFound {
			t.Fatalf("expected 404, got %d", resp.StatusCode)
		}
	})
}

func TestIndexStandardSSHPort(t *testing.T) {
	ts, _ := newTestServer(t, filepath.Join(t.TempDir(), "worker.sock"), func(c *Config) {
		c.SSHHost = "portfolio.example"
		c.SSHPort = 22
	})
	resp, err := http.Get(ts.URL + "/")
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("expected 200, got %d", resp.StatusCode)
	}
	body, err := io.ReadAll(resp.Body)
	if err != nil {
		t.Fatal(err)
	}

	html := string(body)
	const command = "ssh portfolio.example"
	if !strings.Contains(html, `data-ssh-command="`+command+`"`) ||
		!strings.Contains(html, "<code>"+command+"</code>") {
		t.Fatalf("browser terminal setting and displayed guide should both use %q", command)
	}
}

func TestOriginValidation(t *testing.T) {
	t.Run("parse origin", func(t *testing.T) {
		orig, err := parseOrigin("http://127.0.0.1:8080")
		if err != nil {
			t.Fatal(err)
		}
		if !orig.loopback() {
			t.Fatal("expected loopback")
		}
		if orig.websocketURL() != "ws://127.0.0.1:8080" {
			t.Fatalf("unexpected ws url: %s", orig.websocketURL())
		}

		origSecure, err := parseOrigin("https://localhost")
		if err != nil {
			t.Fatal(err)
		}
		if !origSecure.loopback() {
			t.Fatal("expected localhost loopback")
		}
		if origSecure.websocketURL() != "wss://localhost:443" {
			t.Fatalf("unexpected wss url: %s", origSecure.websocketURL())
		}

		// Loopback equivalence: 127.0.0.1 and localhost on same port match.
		if !orig.matches("http://localhost:8080") {
			t.Fatal("expected http://localhost:8080 to match http://127.0.0.1:8080")
		}
		if orig.matches("http://localhost:9090") {
			t.Fatal("expected different port to be rejected")
		}
	})

	t.Run("non-loopback origin in New", func(t *testing.T) {
		_, err := New(Config{
			SSHAddress: "127.0.0.1:2222", HostKey: "/tmp/host.pub",
			Origin:  "http://example.com:80",
			SSHHost: "127.0.0.1",
		})
		if err == nil {
			t.Fatal("expected error for non-loopback origin")
		}
	})

	t.Run("has subprotocol", func(t *testing.T) {
		if !hasSubprotocol([]string{"other, portfolio-terminal-v1"}, Subprotocol) {
			t.Fatal("expected true for matched subprotocol token")
		}
		if hasSubprotocol([]string{"other, portfolio-terminal-v2"}, Subprotocol) {
			t.Fatal("expected false for mismatched subprotocol")
		}
	})
}

func TestWebSocketUpgradeRejections(t *testing.T) {
	ts, _ := newTestServer(t, filepath.Join(t.TempDir(), "worker.sock"), nil)

	t.Run("forbidden origin", func(t *testing.T) {
		status := upgradeStatus(t, ts, func(r *http.Request) {
			r.Header.Set("Origin", "http://attacker.example.com")
		})
		if status != http.StatusForbidden {
			t.Fatalf("expected 403, got %d", status)
		}
	})

	t.Run("missing subprotocol", func(t *testing.T) {
		status := upgradeStatus(t, ts, func(r *http.Request) {
			r.Header.Del("Sec-WebSocket-Protocol")
		})
		if status != http.StatusBadRequest {
			t.Fatalf("expected 400, got %d", status)
		}
	})

	t.Run("unsupported subprotocol", func(t *testing.T) {
		status := upgradeStatus(t, ts, func(r *http.Request) {
			r.Header.Set("Sec-WebSocket-Protocol", "unknown-v1")
		})
		if status != http.StatusBadRequest {
			t.Fatalf("expected 400, got %d", status)
		}
	})
}

func TestAttemptLimiter(t *testing.T) {
	curr := time.Date(2026, 1, 1, 12, 0, 0, 0, time.UTC)
	now := func() time.Time { return curr }

	lim := newAttemptLimiter(2, now)
	if !lim.allow("127.0.0.1") {
		t.Fatal("first attempt should be allowed")
	}
	if !lim.allow("127.0.0.1") {
		t.Fatal("second attempt should be allowed")
	}
	if lim.allow("127.0.0.1") {
		t.Fatal("third attempt should be rejected")
	}

	// Advance time by 1 minute to replenish tokens.
	curr = curr.Add(time.Minute)
	if !lim.allow("127.0.0.1") {
		t.Fatal("attempt after 1 minute should be allowed")
	}
}

func TestTerminalSessionLifecycle(t *testing.T) {
	var fw *fakeWorker
	fw = newFakeWorker(t, func(conn net.Conn, w *session.Writer, open session.OpenRequest) {
		resizeEchoHandler(fw)(conn, w, open)
	})
	ts, _ := newTestServer(t, fw.socket, nil)

	conn := openTerminal(t, ts, 32, 120)

	var opens, conns int
	for i := 0; i < 100; i++ {
		opens, conns, _ = fw.stats()
		if opens == 1 {
			break
		}
		time.Sleep(10 * time.Millisecond)
	}
	if opens != 1 || conns != 1 {
		t.Fatalf("expected 1 open and 1 conn, got %d opens, %d conns", opens, conns)
	}

	// Send terminal input and read echoed output.
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	payload := []byte("hello terminal")
	if err := conn.Write(ctx, websocket.MessageBinary, payload); err != nil {
		t.Fatalf("write input: %v", err)
	}

	typ, out := readMessage(t, conn)
	if typ != websocket.MessageBinary || string(out) != string(payload) {
		t.Fatalf("expected binary echo %q, got typ %d: %q", payload, typ, out)
	}

	// Ack the received bytes.
	sendJSON(t, conn, ackMessage{Type: "ack", Bytes: len(payload)})

	// Send resize request.
	sendJSON(t, conn, resizeMessage{Type: "resize", Rows: 40, Cols: 100})
	time.Sleep(50 * time.Millisecond)

	_, _, resizes := fw.stats()
	if len(resizes) != 1 || resizes[0].Rows != 40 || resizes[0].Cols != 100 {
		t.Fatalf("unexpected resizes recorded: %v", resizes)
	}

	// Trigger worker exit.
	if err := conn.Write(ctx, websocket.MessageBinary, []byte("quit-with-code")); err != nil {
		t.Fatalf("write quit: %v", err)
	}
	ctrl := readControl(t, conn)
	if ctrl["type"] != "exit" || ctrl["code"] != float64(42) {
		t.Fatalf("expected exit with code 42, got %v", ctrl)
	}
}

func TestTerminalSessionWorkerBusy(t *testing.T) {
	fw := newFakeWorker(t, busyHandler)
	ts, _ := newTestServer(t, fw.socket, nil)

	conn := dialTerminal(t, ts, ts.URL)
	sendJSON(t, conn, openMessage{Type: "open", Version: ProtocolVersion, Term: TerminalType, Rows: 24, Cols: 80})

	msg := readControl(t, conn)
	if msg["type"] != "ready" {
		t.Fatalf("expected ready, got %v", msg)
	}
	typ, data := readMessage(t, conn)
	if typ != websocket.MessageBinary || !strings.Contains(string(data), "Portfolio unavailable") {
		t.Fatalf("unexpected output: %q", data)
	}
}

func TestTerminalSessionWorkerUnavailable(t *testing.T) {
	ts, _ := newTestServer(t, filepath.Join(t.TempDir(), "nonexistent.sock"), nil)

	conn := dialTerminal(t, ts, ts.URL)
	sendJSON(t, conn, openMessage{Type: "open", Version: ProtocolVersion, Term: TerminalType, Rows: 24, Cols: 80})

	msg := readControl(t, conn)
	if msg["type"] != "ready" {
		t.Fatalf("expected ready, got %v", msg)
	}
	typ, data := readMessage(t, conn)
	if typ != websocket.MessageBinary || !strings.Contains(string(data), "Portfolio unavailable") {
		t.Fatalf("unexpected output: %q", data)
	}
}

func TestTerminalCapacityLimits(t *testing.T) {
	fw := newFakeWorker(t, echoHandler)
	ts, _ := newTestServer(t, fw.socket, func(c *Config) {
		c.MaxSessions = 1
		c.MaxPerSource = 1
	})

	conn1 := openTerminal(t, ts, 24, 80)

	// Second connection should be rejected with busy code.
	conn2 := dialTerminal(t, ts, ts.URL)
	expectError(t, conn2, codeBusy)

	// Close the first connection.
	conn1.CloseNow()
	time.Sleep(50 * time.Millisecond)

	// Now a new connection can connect.
	conn3 := openTerminal(t, ts, 24, 80)
	conn3.CloseNow()
}

func TestTerminalProtocolErrors(t *testing.T) {
	fw := newFakeWorker(t, echoHandler)
	ts, _ := newTestServer(t, fw.socket, nil)

	t.Run("non-text first frame", func(t *testing.T) {
		c := dialTerminal(t, ts, ts.URL)
		ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		_ = c.Write(ctx, websocket.MessageBinary, []byte("invalid"))
		expectError(t, c, codeProtocol)
	})

	t.Run("invalid open version", func(t *testing.T) {
		c := dialTerminal(t, ts, ts.URL)
		sendJSON(t, c, openMessage{Type: "open", Version: 99, Term: TerminalType, Rows: 24, Cols: 80})
		expectError(t, c, codeProtocol)
	})

	t.Run("invalid open terminal type", func(t *testing.T) {
		c := dialTerminal(t, ts, ts.URL)
		sendJSON(t, c, openMessage{Type: "open", Version: ProtocolVersion, Term: "bad-term", Rows: 24, Cols: 80})
		expectError(t, c, codeProtocol)
	})

	t.Run("invalid open dimensions", func(t *testing.T) {
		c := dialTerminal(t, ts, ts.URL)
		sendJSON(t, c, openMessage{Type: "open", Version: ProtocolVersion, Term: TerminalType, Rows: 0, Cols: 80})
		expectError(t, c, codeProtocol)
	})

	t.Run("invalid ack credit overflow", func(t *testing.T) {
		c := openTerminal(t, ts, 24, 80)
		// Send ack with bytes exceeding the unacknowledged amount.
		sendJSON(t, c, ackMessage{Type: "ack", Bytes: 1000})
		expectError(t, c, codeProtocol)
	})
}

func TestFlowControlAckTimeout(t *testing.T) {
	fw := newFakeWorker(t, floodHandler(5))
	ts, _ := newTestServer(t, fw.socket, func(c *Config) {
		c.OutputWindow = 16 * 1024
		c.AckTimeout = time.Second
	})

	c := openTerminal(t, ts, 24, 80)
	// Read first frame (consumes window).
	typ, _ := readMessage(t, c)
	if typ != websocket.MessageBinary {
		t.Fatalf("expected binary output, got %d", typ)
	}

	// Do not send ack; worker flood should exhaust credit and trigger timeout.
	expectError(t, c, codeTimeout)
}

func TestServerClose(t *testing.T) {
	fw := newFakeWorker(t, echoHandler)
	_, server := newTestServer(t, fw.socket, nil)

	// Closing server with active connections must not panic.
	server.Close()
	if !server.closed.Load() {
		t.Fatal("expected server to be marked closed")
	}
}

func TestTerminalRejectsWrongHostKey(t *testing.T) {
	fw := newFakeWorker(t, echoHandler)
	dir := t.TempDir()
	key := filepath.Join(dir, "wrong_key")
	if output, err := exec.Command("ssh-keygen", "-q", "-t", "ed25519", "-N", "", "-f", key).CombinedOutput(); err != nil {
		t.Fatalf("generate key: %v: %s", err, output)
	}
	ts, _ := newTestServer(t, fw.socket, func(c *Config) { c.HostKey = key + ".pub" })
	conn := dialTerminal(t, ts, ts.URL)
	sendJSON(t, conn, openMessage{Type: "open", Version: ProtocolVersion, Term: TerminalType, Rows: 24, Cols: 80})
	expectError(t, conn, codeUnavailable)
	if opens, _, _ := fw.stats(); opens != 0 {
		t.Fatalf("host key mismatch opened %d worker sessions", opens)
	}
}
