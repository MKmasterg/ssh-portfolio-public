package main

import (
	"io"
	"log"
	"net"
	"sync"
	"time"

	"github.com/MKmasterg/ssh-portfolio-public/internal/session"
	"golang.org/x/crypto/ssh"
)

const (
	relayTimeout = 10 * time.Second
	exitWatchdog = 10 * time.Second
)

func sendExit(ch ssh.Channel, raw net.Conn, code uint32, message string) {
	watchdog := time.AfterFunc(exitWatchdog, func() { raw.Close() })
	defer watchdog.Stop()
	if message != "" {
		if _, err := io.WriteString(ch, message); err != nil {
			return
		}
	}
	ch.SendRequest("exit-status", false, ssh.Marshal(struct{ Status uint32 }{code}))
}

func relay(ch ssh.Channel, requests <-chan *ssh.Request, sock, term string, size session.Size, raw net.Conn) {
	const unavailable = "\r\nPortfolio unavailable.\r\n"
	const ended = "\r\nPortfolio session ended.\r\n"
	conn, e := net.DialTimeout("unix", sock, relayTimeout)
	if e != nil {
		sendExit(ch, raw, 1, unavailable)
		return
	}
	defer conn.Close()
	w := &session.Writer{W: conn, Timeout: relayTimeout}
	if w.JSON(session.Open, session.OpenRequest{Version: 1, Term: term, Rows: size.Rows, Cols: size.Cols}) != nil {
		sendExit(ch, raw, 1, unavailable)
		return
	}
	var mu sync.Mutex
	latest := size
	ready := false
	resizeSignal := make(chan struct{}, 1)
	stopResize := make(chan struct{})
	defer close(stopResize)
	go func() {
		for {
			select {
			case <-resizeSignal:
				mu.Lock()
				v, isReady := latest, ready
				mu.Unlock()
				if isReady {
					if w.JSON(session.Resize, v) != nil {
						conn.Close()
						return
					}
				}
			case <-stopResize:
				return
			}
		}
	}()
	go func() {
		for req := range requests {
			if req.Type == "window-change" {
				var v winReq
				ok := ssh.Unmarshal(req.Payload, &v) == nil && session.ValidSize(int(v.Rows), int(v.Cols))
				if ok {
					mu.Lock()
					latest = session.Size{Rows: int(v.Rows), Cols: int(v.Cols)}
					mu.Unlock()
					select {
					case resizeSignal <- struct{}{}:
					default:
					}
				}
				req.Reply(ok, nil)
			} else {
				req.Reply(false, nil)
			}
		}
		conn.Close()
	}()
	conn.SetReadDeadline(time.Now().Add(relayTimeout))
	t, b, e := session.Read(conn)
	conn.SetReadDeadline(time.Time{})
	if e != nil || t != session.Ready || len(b) != 0 {
		if t == session.Error {
			var f session.Failure
			_ = session.Decode(b, &f)
			log.Printf("worker rejected session: %s", f.Code)
		}
		sendExit(ch, raw, 1, unavailable)
		return
	}
	mu.Lock()
	ready = true
	if latest != size {
		select {
		case resizeSignal <- struct{}{}:
		default:
		}
	}
	mu.Unlock()
	go func() {
		buf := make([]byte, session.MaxDataSize)
		for {
			n, e := ch.Read(buf)
			if n > 0 {
				if w.Send(session.Input, buf[:n]) != nil {
					conn.Close()
					return
				}
			}
			if e != nil {
				if e != io.EOF || w.Send(session.InputEOF, nil) != nil {
					conn.Close()
				}
				return
			}
		}
	}()
	for {
		t, b, e = session.Read(conn)
		if e != nil {
			sendExit(ch, raw, 1, ended)
			return
		}
		switch t {
		case session.Output:
			watchdog := time.AfterFunc(relayTimeout, func() {
				raw.Close()
				conn.Close()
			})
			_, e = ch.Write(b)
			watchdog.Stop()
			if e != nil {
				return
			}
		case session.Exit:
			var status session.ExitStatus
			if session.Decode(b, &status) != nil || status.Code < 0 || status.Code > 255 {
				return
			}
			sendExit(ch, raw, uint32(status.Code), "")
			return
		case session.Error:
			sendExit(ch, raw, 1, ended)
			return
		default:
			return
		}
	}
}
