package main

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"net"
	"time"

	s "github.com/MKmasterg/ssh-portfolio-public/internal/session"
)

func (w *worker) serve(conn net.Conn) {
	defer conn.Close()
	conn.SetReadDeadline(time.Now().Add(engineTimeout))
	typ, b, e := s.Read(conn)
	var o s.OpenRequest
	if e != nil || typ != s.Open || s.Decode(b, &o) != nil || o.Version != 1 || !s.ValidTerm(o.Term) || !s.ValidSize(o.Rows, o.Cols) {
		return
	}
	conn.SetReadDeadline(time.Time{})
	writer := &s.Writer{W: conn, Timeout: engineTimeout}
	fail := func(code string) {
		_ = writer.JSON(s.Error, s.Failure{Code: code})
	}
	w.mu.Lock()
	healthy := w.healthy
	w.mu.Unlock()
	if !healthy {
		fail("unavailable")
		return
	}
	select {
	case w.slots <- struct{}{}:
	default:
		fail("busy")
		return
	}
	name := randomName()
	w.mu.Lock()
	w.active[name] = true
	w.mu.Unlock()
	defer func() {
		conn.Close()
		for {
			if e := w.remove(name); e == nil {
				w.mu.Lock()
				delete(w.active, name)
				w.mu.Unlock()
				<-w.slots
				break
			}
			log.Printf("cleanup retry name=%s", name)
			select {
			case <-w.shutdown:
				return
			case <-time.After(2 * time.Second):
			}
		}
	}()
	ctx, cancel := context.WithTimeout(context.Background(), engineTimeout)
	defer cancel()
	if e = w.createGuest(ctx, name, o); e != nil {
		log.Printf("create failed: %v", e)
		fail("unavailable")
		return
	}
	attach, reader, e := w.attach(ctx, name)
	if e != nil {
		log.Printf("attach failed: %v", e)
		fail("unavailable")
		return
	}
	defer attach.Close()
	waitCtx, waitCancel := context.WithCancel(context.Background())
	defer waitCancel()
	wait := make(chan int, 1)
	// The daemon flushes response headers once next-exit is registered.
	response, e := w.request(waitCtx, "POST", "/containers/"+name+"/wait?condition=next-exit", nil)
	if e != nil || response.StatusCode/100 != 2 {
		if response != nil {
			response.Body.Close()
		}
		fail("unavailable")
		return
	}
	go func() {
		defer response.Body.Close()
		var result struct {
			StatusCode int `json:"StatusCode"`
		}
		if json.NewDecoder(response.Body).Decode(&result) != nil {
			wait <- -1
		} else {
			wait <- result.StatusCode
		}
	}()

	if e = w.call(ctx, "POST", "/containers/"+name+"/start", nil, nil); e != nil {
		log.Printf("start failed: %v", e)
		fail("unavailable")
		return
	}
	if writer.Send(s.Ready, nil) != nil {
		return
	}
	log.Printf("session started name=%s", name)
	defer log.Printf("session ended name=%s", name)
	outputDone := make(chan error, 1)
	inputDone := make(chan error, 1)
	eofSignal := make(chan struct{}, 1)
	activity := make(chan struct{}, 1)
	resize := make(chan s.Size, 1)
	resizeCtx, stopResize := context.WithCancel(context.Background())
	defer stopResize()
	go func() {
		for {
			select {
			case size := <-resize:
				ctx, cancel := context.WithTimeout(resizeCtx, engineTimeout)
				_ = w.call(ctx, "POST", fmt.Sprintf("/containers/%s/resize?h=%d&w=%d", name, size.Rows, size.Cols), nil, nil)
				cancel()
			case <-resizeCtx.Done():
				return
			}
		}
	}()
	go func() {
		buf := make([]byte, s.MaxDataSize)
		for {
			n, err := reader.Read(buf)
			if n > 0 {
				if e := writer.Send(s.Output, buf[:n]); e != nil {
					outputDone <- e
					return
				}
			}
			if err != nil {
				outputDone <- err
				return
			}
		}
	}()
	go func() {
		eof := false
		for {
			t, p, err := s.Read(conn)
			if err != nil {
				inputDone <- err
				return
			}
			switch t {
			case s.Input:
				if eof {
					inputDone <- errors.New("input after EOF")
					return
				}
				attach.SetWriteDeadline(time.Now().Add(engineTimeout))
				if _, err = attach.Write(p); err != nil {
					inputDone <- err
					return
				}
				select {
				case activity <- struct{}{}:
				default:
				}
			case s.Resize:
				var size s.Size
				if s.Decode(p, &size) != nil || !s.ValidSize(size.Rows, size.Cols) {
					inputDone <- errors.New("invalid resize")
					return
				}
				select {
				case resize <- size:
				default:
					select {
					case <-resize:
					default:
					}
					select {
					case resize <- size:
					default:
					}
				}
			case s.InputEOF:
				if eof || len(p) != 0 {
					inputDone <- errors.New("invalid EOF")
					return
				}
				eof = true
				eofSignal <- struct{}{}
			default:
				inputDone <- errors.New("invalid order")
				return
			}
		}
	}()

	idle := time.NewTimer(w.idleTimeout)
	defer idle.Stop()
	absolute := time.NewTimer(w.sessionTimeout)
	defer absolute.Stop()
	var eofTimer <-chan time.Time
	for {
		select {
		case <-activity:
			idle.Reset(w.idleTimeout)
		case <-eofSignal:
			eofTimer = time.After(outputDrain)
		case <-eofTimer:
			return
		case code := <-wait:
			if code < 0 {
				return
			}
			select {
			case <-outputDone:
			case <-time.After(outputDrain):
				return
			case <-inputDone:
				return
			case <-absolute.C:
				return
			}
			_ = writer.JSON(s.Exit, s.ExitStatus{Code: code})
			log.Printf("session exited name=%s status=%d", name, code)
			return
		case <-outputDone:
			select {
			case code := <-wait:
				if code >= 0 {
					_ = writer.JSON(s.Exit, s.ExitStatus{Code: code})
					log.Printf("session exited name=%s status=%d", name, code)
				}
			case <-time.After(outputDrain):
			case <-inputDone:
			case <-absolute.C:
			}
			return
		case <-inputDone:
			return
		case <-idle.C:
			log.Printf("session idle timeout name=%s", name)
			return
		case <-absolute.C:
			log.Printf("session duration limit name=%s", name)
			return
		}
	}
}
