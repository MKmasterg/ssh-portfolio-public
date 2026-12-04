package main

import (
	"bufio"
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"strings"
	"sync"
	"time"
)

type worker struct {
	docker, image, installation string
	runtime                     string
	projectCache                string
	idleTimeout, sessionTimeout time.Duration
	client                      *http.Client
	slots                       chan struct{}
	mu                          sync.Mutex
	active                      map[string]bool
	healthy                     bool
	shutdown                    <-chan struct{}
}

const engineTimeout = 10 * time.Second
const outputDrain = 2 * time.Second
const installationLabel = "ssh-portfolio.installation"

func (w *worker) request(ctx context.Context, method, path string, body io.Reader) (*http.Response, error) {
	req, e := http.NewRequestWithContext(ctx, method, "http://docker/v1.42"+path, body)
	if e != nil {
		return nil, e
	}
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	return w.client.Do(req)
}
func (w *worker) call(ctx context.Context, method, path string, body io.Reader, out any) error {
	r, e := w.request(ctx, method, path, body)
	if e != nil {
		return e
	}
	defer r.Body.Close()
	if r.StatusCode < 200 || r.StatusCode >= 300 {
		return fmt.Errorf("Docker %s %s: %s", method, path, r.Status)
	}
	if out != nil {
		return json.NewDecoder(r.Body).Decode(out)
	}
	return nil
}
func (w *worker) remove(name string) error {
	ctx, c := context.WithTimeout(context.Background(), engineTimeout)
	defer c()
	r, e := w.request(ctx, "DELETE", "/containers/"+name+"?force=1", nil)
	if e != nil {
		return e
	}
	defer r.Body.Close()
	if r.StatusCode == 404 || r.StatusCode/100 == 2 {
		return nil
	}
	return fmt.Errorf("remove: %s", r.Status)
}
func (w *worker) reconcile() error {
	ctx, c := context.WithTimeout(context.Background(), engineTimeout)
	defer c()
	f, _ := json.Marshal(map[string][]string{"label": {installationLabel + "=" + w.installation}})
	var list []struct {
		ID    string   `json:"Id"`
		Names []string `json:"Names"`
	}
	if e := w.call(ctx, "GET", "/containers/json?all=1&filters="+url.QueryEscape(string(f)), nil, &list); e != nil {
		return e
	}
	for _, v := range list {
		w.mu.Lock()
		active := false
		for _, n := range v.Names {
			if w.active[strings.TrimPrefix(n, "/")] {
				active = true
			}
		}
		w.mu.Unlock()
		if !active {
			if e := w.remove(v.ID); e != nil {
				return e
			}
		}
	}
	return nil
}
func randomName() string {
	var b [16]byte
	if _, e := rand.Read(b[:]); e != nil {
		panic(e)
	}
	return "portfolio-" + hex.EncodeToString(b[:])
}
func (w *worker) attach(ctx context.Context, name string) (net.Conn, *bufio.Reader, error) {
	d := net.Dialer{}
	c, e := d.DialContext(ctx, "unix", w.docker)
	if e != nil {
		return nil, nil, e
	}
	if deadline, ok := ctx.Deadline(); ok {
		c.SetDeadline(deadline)
	}
	req, e := http.NewRequest("POST", "http://docker/v1.42/containers/"+name+"/attach?stream=1&stdin=1&stdout=1&stderr=1", nil)
	if e != nil {
		c.Close()
		return nil, nil, e
	}
	req.Header.Set("Connection", "Upgrade")
	req.Header.Set("Upgrade", "tcp")
	if e = req.Write(c); e != nil {
		c.Close()
		return nil, nil, e
	}
	br := bufio.NewReader(c)
	resp, e := http.ReadResponse(br, req)
	if e != nil {
		c.Close()
		return nil, nil, e
	}
	if resp.StatusCode != 101 {
		c.Close()
		return nil, nil, fmt.Errorf("attach: %s", resp.Status)
	}
	c.SetDeadline(time.Time{})
	return c, br, nil
}

// preflight verifies that the engine can enforce the guest limits.
func (w *worker) preflight(ctx context.Context) error {
	var info struct {
		OSType      string
		MemoryLimit bool
		PidsLimit   bool
		CPUCfsQuota bool
		Runtimes    map[string]json.RawMessage
	}
	err := w.call(ctx, "GET", "/info", nil, &info)
	if err == nil {
		err = w.call(ctx, "GET", "/images/"+url.PathEscape(w.image)+"/json", nil, nil)
	}
	if err != nil {
		return err
	}
	if w.runtime != "" {
		if _, ok := info.Runtimes[w.runtime]; !ok {
			return fmt.Errorf("Docker runtime %q is unavailable", w.runtime)
		}
	}
	if info.OSType != "linux" || !info.MemoryLimit || !info.PidsLimit || !info.CPUCfsQuota {
		return errors.New("Linux engine with CPU, memory, and PID controls required")
	}
	return nil
}
