package webterm

import (
	"context"
	"errors"
	"io"
	"log"
	"net"
	"sync"
	"sync/atomic"
	"time"

	"github.com/MKmasterg/ssh-portfolio-public/internal/session"
	"github.com/coder/websocket"
	"golang.org/x/crypto/ssh"
)

func contextWithTimeout(d time.Duration) (context.Context, context.CancelFunc) {
	return context.WithTimeout(context.Background(), d)
}

// serveTerminal validates the open message, starts one worker session and
// relays frames until either side closes. It never returns while the session
// is still connected.
func (s *Server) serveTerminal(ws *websocket.Conn, source string) {
	ctx, cancel := context.WithTimeout(context.Background(), s.cfg.SetupTimeout)
	typ, data, err := ws.Read(ctx)
	cancel()
	if err != nil {
		return
	}
	if typ != websocket.MessageText {
		sendError(ws, codeProtocol, s.cfg.WriteTimeout)
		return
	}
	open, err := decodeOpen(data)
	if err != nil {
		sendError(ws, codeProtocol, s.cfg.WriteTimeout)
		return
	}

	raw, err := net.DialTimeout("tcp", s.cfg.SSHAddress, s.cfg.SetupTimeout)
	if err != nil {
		sendError(ws, codeUnavailable, s.cfg.WriteTimeout)
		return
	}
	defer raw.Close()
	raw.SetDeadline(time.Now().Add(s.cfg.SetupTimeout))
	cc, chans, reqs, err := ssh.NewClientConn(raw, s.cfg.SSHAddress, &ssh.ClientConfig{User: "guest", HostKeyCallback: ssh.FixedHostKey(s.hostKey)})
	if err != nil {
		log.Printf("SSH connection failed: %v", err)
		sendError(ws, codeUnavailable, s.cfg.WriteTimeout)
		return
	}
	client := ssh.NewClient(cc, chans, reqs)
	defer client.Close()
	sshSession, err := client.NewSession()
	if err != nil {
		sendError(ws, codeUnavailable, s.cfg.WriteTimeout)
		return
	}
	defer sshSession.Close()
	input, err := sshSession.StdinPipe()
	if err != nil {
		sendError(ws, codeUnavailable, s.cfg.WriteTimeout)
		return
	}
	output, err := sshSession.StdoutPipe()
	if err != nil {
		sendError(ws, codeUnavailable, s.cfg.WriteTimeout)
		return
	}
	if err = sshSession.RequestPty(open.Term, open.Rows, open.Cols, ssh.TerminalModes{}); err != nil {
		sendError(ws, codeUnavailable, s.cfg.WriteTimeout)
		return
	}
	if err = sshSession.Shell(); err != nil {
		sendError(ws, codeUnavailable, s.cfg.WriteTimeout)
		return
	}
	raw.SetDeadline(time.Time{})

	r := &relay{
		srv:        s,
		ws:         ws,
		conn:       raw,
		sshSession: sshSession,
		input:      input,
		output:     output,
		credit:     s.cfg.OutputWindow,
		window:     s.cfg.OutputWindow,
		wake:       make(chan struct{}, 1),
		resize:     make(chan session.Size, 1),
		done:       make(chan struct{}),
	}
	if err := r.write(websocket.MessageText, encode(readyMessage{Type: "ready"})); err != nil {
		// A client that leaves during setup still releases the worker.
		r.stop(nil)
		return
	}
	go r.readClient()
	go r.resizeLoop()
	r.readWorker()
}

type relay struct {
	srv        *Server
	ws         *websocket.Conn
	conn       net.Conn
	sshSession *ssh.Session
	input      io.WriteCloser
	output     io.Reader

	mu     sync.Mutex
	credit int
	window int
	wake   chan struct{}

	resize chan session.Size
	done   chan struct{}
	once   atomic.Bool

	wmu sync.Mutex
}

// stop finishes the session. Only the first caller sends an optional final
// message. Later callers are no-ops.
func (r *relay) stop(final []byte) {
	if !r.once.CompareAndSwap(false, true) {
		return
	}
	close(r.done)
	if final != nil {
		_ = r.write(websocket.MessageText, final)
	}
	r.conn.Close()
	r.ws.CloseNow()
}

func (r *relay) write(typ websocket.MessageType, data []byte) error {
	ctx, cancel := contextWithTimeout(r.srv.cfg.WriteTimeout)
	defer cancel()
	r.wmu.Lock()
	defer r.wmu.Unlock()
	return r.ws.Write(ctx, typ, data)
}

func (r *relay) readWorker() {
	buf := make([]byte, maxInputSize)
	for {
		n, err := r.output.Read(buf)
		if n > 0 {
			if !r.takeCredit(n) {
				r.stop(encode(errorMessage{Type: "error", Code: codeTimeout}))
				return
			}
			if r.write(websocket.MessageBinary, buf[:n]) != nil {
				r.stop(nil)
				return
			}
		}
		if err != nil {
			waitErr := r.sshSession.Wait()
			code := 0
			var exit *ssh.ExitError
			if errors.As(waitErr, &exit) {
				code = exit.ExitStatus()
			} else if waitErr != nil {
				r.stop(encode(errorMessage{Type: "error", Code: codeEnded}))
				return
			}
			r.stop(encode(exitMessage{Type: "exit", Code: code}))
			return
		}
	}
}

func (r *relay) readClient() {
	for {
		typ, data, err := r.ws.Read(context.Background())
		if err != nil {
			r.stop(nil)
			return
		}
		switch typ {
		case websocket.MessageBinary:
			if len(data) > maxInputSize {
				r.stop(encode(errorMessage{Type: "error", Code: codeProtocol}))
				return
			}
			if err := func() error { _, err := r.input.Write(data); return err }(); err != nil {
				r.stop(nil)
				return
			}
		case websocket.MessageText:
			if len(data) > session.MaxControlSize {
				r.stop(encode(errorMessage{Type: "error", Code: codeProtocol}))
				return
			}
			kind, err := messageType(data)
			if err != nil {
				r.stop(encode(errorMessage{Type: "error", Code: codeProtocol}))
				return
			}
			switch kind {
			case "resize":
				size, err := decodeResize(data)
				if err != nil {
					r.stop(encode(errorMessage{Type: "error", Code: codeProtocol}))
					return
				}
				r.queueResize(size)
			case "ack":
				n, err := decodeAck(data)
				if err != nil || !r.addCredit(n) {
					r.stop(encode(errorMessage{Type: "error", Code: codeProtocol}))
					return
				}
			default:
				r.stop(encode(errorMessage{Type: "error", Code: codeProtocol}))
				return
			}
		default:
			r.stop(encode(errorMessage{Type: "error", Code: codeProtocol}))
			return
		}
	}
}

func (r *relay) resizeLoop() {
	for {
		select {
		case size := <-r.resize:
			if r.sshSession.WindowChange(size.Rows, size.Cols) != nil {
				r.stop(nil)
				return
			}
		case <-r.done:
			return
		}
	}
}

func (r *relay) queueResize(size session.Size) {
	select {
	case r.resize <- size:
		return
	default:
	}
	select {
	case <-r.resize:
	default:
	}
	select {
	case r.resize <- size:
	default:
	}
}

func (r *relay) takeCredit(n int) bool {
	timer := time.NewTimer(r.srv.cfg.AckTimeout)
	defer timer.Stop()
	for {
		r.mu.Lock()
		if r.credit >= n {
			r.credit -= n
			r.mu.Unlock()
			return true
		}
		r.mu.Unlock()
		select {
		case <-r.wake:
		case <-r.done:
			return false
		case <-timer.C:
			return false
		}
	}
}

func (r *relay) addCredit(n int) bool {
	r.mu.Lock()
	if n > r.window-r.credit {
		r.mu.Unlock()
		return false
	}
	r.credit += n
	r.mu.Unlock()
	select {
	case r.wake <- struct{}{}:
	default:
	}
	return true
}
