package webterm

import (
	"context"
	"encoding/json"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/coder/websocket"
)

// newTestServer starts an adapter on 127.0.0.1 with the origin matching the
// listener, as the web binary would.
func newTestServer(t *testing.T, workerSocket string, mutate func(*Config)) (*httptest.Server, *Server) {
	t.Helper()
	ts := httptest.NewUnstartedServer(nil)
	t.Cleanup(ts.Close)
	host := ts.Listener.Addr().String()
	dir := t.TempDir()
	key := filepath.Join(dir, "host_key")
	if out, err := exec.Command("ssh-keygen", "-q", "-t", "ed25519", "-N", "", "-f", key).CombinedOutput(); err != nil {
		t.Fatalf("key: %v %s", err, out)
	}
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	address := listener.Addr().String()
	if err := listener.Close(); err != nil {
		t.Fatal(err)
	}
	binary := filepath.Join(dir, "gateway")
	build := exec.Command("go", "build", "-o", binary, "../../cmd/gateway")
	if out, err := build.CombinedOutput(); err != nil {
		t.Fatalf("build gateway: %v %s", err, out)
	}
	gateway := exec.Command(binary, "-listen", address, "-host-key", key, "-worker-socket", workerSocket)
	gateway.Stderr = os.Stderr
	if err := gateway.Start(); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { gateway.Process.Kill(); gateway.Wait() })
	ready := false
	for i := 0; i < 100; i++ {
		c, err := net.DialTimeout("tcp", address, 50*time.Millisecond)
		if err == nil {
			c.Close()
			ready = true
			break
		}
		time.Sleep(10 * time.Millisecond)
	}
	if !ready {
		t.Fatal("SSH gateway did not start")
	}
	cfg := Config{
		SSHAddress: address,
		HostKey:    key + ".pub",
		Origin:     "http://" + host,
		SSHHost:    "127.0.0.1",
		SSHPort:    2222,
	}
	if mutate != nil {
		mutate(&cfg)
	}
	server, err := New(cfg)
	if err != nil {
		t.Fatalf("New: %v", err)
	}
	ts.Config.Handler = server
	ts.Start()
	t.Cleanup(server.Close)
	return ts, server
}

func wsURL(ts *httptest.Server) string {
	return "ws" + strings.TrimPrefix(ts.URL, "http") + "/ws"
}

func dialTerminal(t *testing.T, ts *httptest.Server, origin string) *websocket.Conn {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	conn, _, err := websocket.Dial(ctx, wsURL(ts), &websocket.DialOptions{
		Subprotocols: []string{Subprotocol},
		HTTPHeader:   http.Header{"Origin": []string{origin}},
	})
	if err != nil {
		t.Fatalf("dial: %v", err)
	}
	t.Cleanup(func() { conn.CloseNow() })
	return conn
}

func readMessage(t *testing.T, c *websocket.Conn) (websocket.MessageType, []byte) {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	typ, data, err := c.Read(ctx)
	if err != nil {
		t.Fatalf("read: %v", err)
	}
	return typ, data
}

func readControl(t *testing.T, c *websocket.Conn) map[string]any {
	t.Helper()
	typ, data := readMessage(t, c)
	if typ != websocket.MessageText {
		t.Fatalf("expected control message, got type %d: %q", typ, data)
	}
	var v map[string]any
	if err := json.Unmarshal(data, &v); err != nil {
		t.Fatalf("decode control %q: %v", data, err)
	}
	return v
}

func expectError(t *testing.T, c *websocket.Conn, code string) {
	t.Helper()
	msg := readControl(t, c)
	if msg["type"] != "error" || msg["code"] != code {
		t.Fatalf("expected error %q, got %v", code, msg)
	}
}

func sendJSON(t *testing.T, c *websocket.Conn, v any) {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	if err := c.Write(ctx, websocket.MessageText, encode(v)); err != nil {
		t.Fatalf("send: %v", err)
	}
}

func openTerminal(t *testing.T, ts *httptest.Server, rows, cols int) *websocket.Conn {
	t.Helper()
	c := dialTerminal(t, ts, ts.URL)
	sendJSON(t, c, openMessage{Type: "open", Version: ProtocolVersion, Term: TerminalType, Rows: rows, Cols: cols})
	msg := readControl(t, c)
	if msg["type"] != "ready" {
		t.Fatalf("expected ready, got %v", msg)
	}
	return c
}

// upgradeStatus performs a raw WebSocket handshake attempt and returns the
// HTTP status before any upgrade happens.
func upgradeStatus(t *testing.T, ts *httptest.Server, mutate func(*http.Request)) int {
	t.Helper()
	req, err := http.NewRequest(http.MethodGet, ts.URL+"/ws", nil)
	if err != nil {
		t.Fatal(err)
	}
	req.Header.Set("Connection", "Upgrade")
	req.Header.Set("Upgrade", "websocket")
	req.Header.Set("Sec-WebSocket-Version", "13")
	req.Header.Set("Sec-WebSocket-Key", "dGhlIHNhbXBsZSBub25jZQ==")
	req.Header.Set("Sec-WebSocket-Protocol", Subprotocol)
	req.Header.Set("Origin", ts.URL)
	if mutate != nil {
		mutate(req)
	}
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatalf("handshake: %v", err)
	}
	defer resp.Body.Close()
	return resp.StatusCode
}

func drainUntilClose(t *testing.T, c *websocket.Conn) {
	t.Helper()
	for {
		ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		_, _, err := c.Read(ctx)
		cancel()
		if err != nil {
			return
		}
	}
}
