package main

import (
	"net"
	"time"

	"github.com/MKmasterg/ssh-portfolio-public/internal/session"
	"golang.org/x/crypto/ssh"
)

const (
	handshakeTimeout = 5 * time.Second
	setupTimeout     = 10 * time.Second
	drainTimeout     = 2 * time.Second
)

type ptyReq struct {
	Term                      string
	Cols, Rows, Width, Height uint32
	Modes                     string
}
type winReq struct{ Cols, Rows, Width, Height uint32 }

func serve(raw net.Conn, config *ssh.ServerConfig, sock string, downloads *downloadService) {
	raw.SetDeadline(time.Now().Add(handshakeTimeout))
	conn, chans, reqs, err := ssh.NewServerConn(raw, config)
	if err != nil {
		return
	}
	defer conn.Close()
	raw.SetDeadline(time.Time{})
	go ssh.DiscardRequests(reqs)
	timer := time.AfterFunc(setupTimeout, func() { conn.Close() })
	defer timer.Stop()
	for ch := range chans {
		if ch.ChannelType() != "session" {
			ch.Reject(ssh.Prohibited, "only one session is allowed")
			continue
		}
		channel, requests, err := ch.Accept()
		if err != nil {
			return
		}
		go func() {
			for other := range chans {
				other.Reject(ssh.Prohibited, "only one session is allowed")
			}
		}()
		handle(channel, requests, sock, timer, raw, downloads)
		// Let the client read the final channel messages and disconnect cleanly.
		raw.SetDeadline(time.Now().Add(drainTimeout))
		_ = conn.Wait()
		return
	}
}

func handle(ch ssh.Channel, requests <-chan *ssh.Request, sock string, timer *time.Timer, raw net.Conn, downloads *downloadService) {
	defer ch.Close()
	var term string
	size := session.Size{Rows: 24, Cols: 80}
	for req := range requests {
		switch req.Type {
		case "pty-req":
			var v ptyReq
			if term != "" || ssh.Unmarshal(req.Payload, &v) != nil {
				req.Reply(false, nil)
				continue
			}
			if session.ValidSize(int(v.Rows), int(v.Cols)) {
				size = session.Size{Rows: int(v.Rows), Cols: int(v.Cols)}
			}
			term = v.Term
			if !session.ValidTerm(term) {
				term = "xterm"
			}
			req.Reply(true, nil)
		case "window-change":
			var v winReq
			ok := term != "" && ssh.Unmarshal(req.Payload, &v) == nil && session.ValidSize(int(v.Rows), int(v.Cols))
			if ok {
				size = session.Size{Rows: int(v.Rows), Cols: int(v.Cols)}
			}
			req.Reply(ok, nil)
		case "shell":
			if term == "" || len(req.Payload) != 0 {
				req.Reply(false, nil)
				continue
			}
			req.Reply(true, nil)
			timer.Stop()
			relay(ch, requests, sock, term, size, raw)
			return
		case "subsystem":
			var request struct{ Name string }
			if term != "" || downloads == nil || ssh.Unmarshal(req.Payload, &request) != nil || request.Name != "sftp" {
				req.Reply(false, nil)
				continue
			}
			select {
			case downloads.slots <- struct{}{}:
			default:
				req.Reply(false, nil)
				return
			}
			defer func() { <-downloads.slots }()
			if req.Reply(true, nil) != nil {
				return
			}
			timer.Stop()
			go ssh.DiscardRequests(requests)
			downloads.serve(ch, raw)
			return
		default:
			req.Reply(false, nil)
		}
	}
}
