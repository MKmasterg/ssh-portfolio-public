package webterm

import (
	"log"
	"net"
	"net/http"
	"time"

	"github.com/coder/websocket"
)

func (s *Server) serveWebSocket(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}
	origins := r.Header.Values("Origin")
	if len(origins) != 1 || !s.origin.matches(origins[0]) {
		http.Error(w, "forbidden origin", http.StatusForbidden)
		return
	}
	if !hasSubprotocol(r.Header.Values("Sec-WebSocket-Protocol"), Subprotocol) {
		http.Error(w, "unsupported subprotocol", http.StatusBadRequest)
		return
	}
	source, ok := s.requestSource(r)
	if !ok {
		http.Error(w, "invalid proxy source", http.StatusForbidden)
		return
	}
	if s.closed.Load() || !s.limiter.allow(source) {
		http.Error(w, "too many attempts", http.StatusTooManyRequests)
		return
	}
	ws, err := websocket.Accept(w, r, &websocket.AcceptOptions{
		Subprotocols: []string{Subprotocol},
		// Origin is checked exactly above; the library pattern check is broader.
		InsecureSkipVerify: true,
	})
	if err != nil {
		return
	}
	defer ws.CloseNow()
	if ws.Subprotocol() != Subprotocol {
		return
	}
	ws.SetReadLimit(maxInputSize)
	s.activeWS.Store(ws, struct{}{})
	defer s.activeWS.Delete(ws)

	if !s.acquire(source) {
		sendError(ws, codeBusy, s.cfg.WriteTimeout)
		return
	}
	defer s.release(source)
	log.Printf("browser session started src=%s", source)
	s.serveTerminal(ws, source)
	log.Printf("browser session ended src=%s", source)
}

func (s *Server) acquire(source string) bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.closed.Load() || s.active >= s.cfg.MaxSessions || s.perSource[source] >= s.cfg.MaxPerSource {
		return false
	}
	s.active++
	s.perSource[source]++
	return true
}

func (s *Server) release(source string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.active--
	s.perSource[source]--
	if s.perSource[source] <= 0 {
		delete(s.perSource, source)
	}
}

func (s *Server) requestSource(r *http.Request) (string, bool) {
	peer, _, err := net.SplitHostPort(r.RemoteAddr)
	if !s.cfg.TrustLoopbackProxy {
		if err != nil {
			return r.RemoteAddr, true
		}
		return peer, true
	}

	addresses := r.Header.Values("X-Real-IP")
	if err != nil || !net.ParseIP(peer).IsLoopback() || len(addresses) != 1 {
		return "", false
	}
	ip := net.ParseIP(addresses[0])
	if ip == nil {
		return "", false
	}
	return ip.String(), true
}

func sendError(ws *websocket.Conn, code string, timeout time.Duration) {
	ctx, cancel := contextWithTimeout(timeout)
	defer cancel()
	_ = ws.Write(ctx, websocket.MessageText, encode(errorMessage{Type: "error", Code: code}))
}
