package webterm

import (
	"net"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/MKmasterg/ssh-portfolio-public/internal/session"
)

// fakeWorker is a minimal worker speaking the session protocol. handler runs
// after the adapter's Open frame is accepted and Ready is sent.
type fakeWorker struct {
	socket string
	ln     net.Listener

	mu       sync.Mutex
	resizes  []session.Size
	opens    int
	conns    int
	lastOpen session.OpenRequest
}

func newFakeWorker(t *testing.T, handler func(conn net.Conn, w *session.Writer, open session.OpenRequest)) *fakeWorker {
	t.Helper()
	socket := filepath.Join(t.TempDir(), "worker.sock")
	ln, err := net.Listen("unix", socket)
	if err != nil {
		t.Fatalf("listen: %v", err)
	}
	w := &fakeWorker{socket: socket, ln: ln}
	go func() {
		for {
			conn, err := ln.Accept()
			if err != nil {
				return
			}
			w.recordAccept()
			writer := &session.Writer{W: conn, Timeout: 5 * time.Second}
			conn.SetReadDeadline(time.Now().Add(5 * time.Second))
			typ, data, err := session.Read(conn)
			conn.SetReadDeadline(time.Time{})
			if err != nil || typ != session.Open {
				conn.Close()
				continue
			}
			var open session.OpenRequest
			if session.Decode(data, &open) != nil || open.Version != 1 {
				conn.Close()
				continue
			}
			w.recordOpen(open)
			if handler != nil {
				handler(conn, writer, open)
				continue
			}
			if writer.Send(session.Ready, nil) != nil {
				conn.Close()
				continue
			}
		}
	}()
	t.Cleanup(func() { ln.Close() })
	return w
}

func (w *fakeWorker) recordAccept() {
	w.mu.Lock()
	w.conns++
	w.mu.Unlock()
}

func (w *fakeWorker) recordOpen(open session.OpenRequest) {
	w.mu.Lock()
	defer w.mu.Unlock()
	w.opens++
	w.lastOpen = open
}

func (w *fakeWorker) recordResize(size session.Size) {
	w.mu.Lock()
	defer w.mu.Unlock()
	w.resizes = append(w.resizes, size)
}

func (w *fakeWorker) stats() (opens, conns int, resizes []session.Size) {
	w.mu.Lock()
	defer w.mu.Unlock()
	return w.opens, w.conns, append([]session.Size(nil), w.resizes...)
}

// echoHandler echoes input back as output and exits on the marker command.
func echoHandler(conn net.Conn, w *session.Writer, _ session.OpenRequest) {
	defer conn.Close()
	if w.Send(session.Ready, nil) != nil {
		return
	}
	for {
		typ, data, err := session.Read(conn)
		if err != nil {
			return
		}
		switch typ {
		case session.Input:
			if strings.Contains(string(data), "quit-with-code") {
				_ = w.JSON(session.Exit, session.ExitStatus{Code: 42})
				return
			}
			if w.Send(session.Output, data) != nil {
				return
			}
		case session.Resize:
			// Handled by resizeEchoHandler when recording is needed.
		default:
			return
		}
	}
}

// resizeEchoHandler records resize events on the given fakeWorker and
// echoes input like echoHandler.
func resizeEchoHandler(fw *fakeWorker) func(net.Conn, *session.Writer, session.OpenRequest) {
	return func(conn net.Conn, w *session.Writer, _ session.OpenRequest) {
		defer conn.Close()
		if w.Send(session.Ready, nil) != nil {
			return
		}
		for {
			typ, data, err := session.Read(conn)
			if err != nil {
				return
			}
			switch typ {
			case session.Input:
				if strings.Contains(string(data), "quit-with-code") {
					_ = w.JSON(session.Exit, session.ExitStatus{Code: 42})
					return
				}
				if w.Send(session.Output, data) != nil {
					return
				}
			case session.Resize:
				var size session.Size
				if session.Decode(data, &size) != nil {
					return
				}
				fw.recordResize(size)
			default:
				return
			}
		}
	}
}

// busyHandler rejects the session with the worker's busy code.
func busyHandler(conn net.Conn, w *session.Writer, _ session.OpenRequest) {
	defer conn.Close()
	_ = w.JSON(session.Error, session.Failure{Code: "busy"})
}

// floodHandler writes count full-size output frames without waiting.
func floodHandler(count int) func(conn net.Conn, w *session.Writer, _ session.OpenRequest) {
	return func(conn net.Conn, w *session.Writer, _ session.OpenRequest) {
		defer conn.Close()
		if w.Send(session.Ready, nil) != nil {
			return
		}
		frame := make([]byte, session.MaxDataSize)
		for i := 0; i < count; i++ {
			if w.Send(session.Output, frame) != nil {
				return
			}
		}
		_ = w.JSON(session.Exit, session.ExitStatus{Code: 0})
	}
}
