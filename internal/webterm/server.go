package webterm

import (
	"bytes"
	"errors"
	"fmt"
	"html/template"
	"log"
	"net"
	"net/http"
	"os"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"

	"github.com/coder/websocket"
	"golang.org/x/crypto/ssh"
)

const (
	minCols = 120
	minRows = 32
)

// Server serves the connection guide and the terminal WebSocket endpoint.
type Server struct {
	cfg     Config
	origin  browserOrigin
	hostKey ssh.PublicKey
	page    *template.Template
	csp     string

	limiter *attemptLimiter

	mu        sync.Mutex
	active    int
	perSource map[string]int

	activeWS sync.Map
	closed   atomic.Bool
}

// New validates the configuration and prepares the embedded page.
func New(cfg Config) (*Server, error) {
	origin, err := parseOrigin(cfg.Origin)
	if err != nil {
		return nil, fmt.Errorf("origin: %w", err)
	}
	if cfg.TrustLoopbackProxy {
		if origin.loopback() || origin.scheme != "https" {
			return nil, errors.New("loopback proxy mode requires a public HTTPS origin")
		}
	} else if !origin.loopback() {
		return nil, errors.New("origin must be a loopback address")
	}
	cfg.applyDefaults()
	if err := cfg.validate(); err != nil {
		return nil, err
	}
	hostKey, err := loadHostKey(cfg.HostKey)
	if err != nil {
		return nil, err
	}
	page, err := template.ParseFS(files, "index.html")
	if err != nil {
		return nil, err
	}
	s := &Server{
		cfg:       cfg,
		origin:    origin,
		hostKey:   hostKey,
		page:      page,
		limiter:   newAttemptLimiter(cfg.AttemptsPerMinute, nil),
		perSource: make(map[string]int),
	}
	wsURL := origin.websocketURL()
	if origin.loopback() {
		_, port, err := net.SplitHostPort(origin.host)
		if err == nil {
			if origin.scheme == "https" {
				wsURL = fmt.Sprintf("wss://%s wss://localhost:%s wss://127.0.0.1:%s wss://[::1]:%s", origin.host, port, port, port)
			} else {
				wsURL = fmt.Sprintf("ws://%s ws://localhost:%s ws://127.0.0.1:%s ws://[::1]:%s", origin.host, port, port, port)
			}
		}
	}
	s.csp = fmt.Sprintf(
		"default-src 'none'; script-src 'self'; style-src 'self' 'unsafe-inline'; img-src 'self' data:; "+
			"connect-src 'self' %s; base-uri 'none'; form-action 'none'; frame-ancestors 'none'; object-src 'none'",
		wsURL)
	return s, nil
}

func loadHostKey(path string) (ssh.PublicKey, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, fmt.Errorf("host key: %w", err)
	}
	key, _, _, _, err := ssh.ParseAuthorizedKey(data)
	if err != nil {
		return nil, fmt.Errorf("host key: %w", err)
	}
	return key, nil
}

// Close ends active browser sessions and refuses new ones.
func (s *Server) Close() {
	s.closed.Store(true)
	s.activeWS.Range(func(key, value any) bool {
		key.(*websocket.Conn).CloseNow()
		return true
	})
}

func (s *Server) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Security-Policy", s.csp)
	w.Header().Set("X-Content-Type-Options", "nosniff")
	w.Header().Set("X-Frame-Options", "DENY")
	w.Header().Set("Referrer-Policy", "no-referrer")
	w.Header().Set("Cross-Origin-Opener-Policy", "same-origin")
	w.Header().Set("Cross-Origin-Resource-Policy", "same-origin")
	w.Header().Set("Cache-Control", "no-cache")

	switch r.URL.Path {
	case "/":
		if r.Method != http.MethodGet && r.Method != http.MethodHead {
			http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
			return
		}
		s.serveIndex(w)
	case "/ws":
		s.serveWebSocket(w, r)
	default:
		asset, ok := assets[r.URL.Path]
		if !ok || (r.Method != http.MethodGet && r.Method != http.MethodHead) {
			http.NotFound(w, r)
			return
		}
		w.Header().Set("Content-Type", asset.contentType)
		_, _ = w.Write(asset.body)
	}
}

type pageData struct {
	SSHCommand  string
	SSHHost     string
	SSHPort     int
	Subprotocol string
	MinCols     int
	MinRows     int
}

func (s *Server) serveIndex(w http.ResponseWriter) {
	host := s.cfg.SSHHost
	if strings.Contains(host, ":") {
		host = "[" + host + "]"
	}
	command := "ssh " + host
	if s.cfg.SSHPort != 22 {
		command = "ssh -p " + strconv.Itoa(s.cfg.SSHPort) + " " + host
	}
	data := pageData{
		SSHCommand:  command,
		SSHHost:     s.cfg.SSHHost,
		SSHPort:     s.cfg.SSHPort,
		Subprotocol: Subprotocol,
		MinCols:     minCols,
		MinRows:     minRows,
	}
	var buf bytes.Buffer
	if err := s.page.Execute(&buf, data); err != nil {
		log.Printf("render page: %v", err)
		http.Error(w, "internal error", http.StatusInternalServerError)
		return
	}
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.Header().Set("Cache-Control", "no-store")
	_, _ = w.Write(buf.Bytes())
}
