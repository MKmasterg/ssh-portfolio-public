// Worker owns Docker access. Its socket accepts only the fixed session protocol.
package main

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"flag"
	"log"
	"net"
	"net/http"
	"os"
	"os/signal"
	"path/filepath"
	"strings"
	"sync"
	"syscall"
	"time"
)

func main() {
	var sock, docker, image, runtime, id, projectCache string
	var capacity int
	var idleTimeout, sessionTimeout time.Duration
	flag.StringVar(&sock, "socket", "", "private worker socket path")
	flag.StringVar(&docker, "docker-socket", "/var/run/docker.sock", "Docker Engine Unix socket")
	flag.StringVar(&image, "image", "ssh-portfolio-guest:local", "fixed guest image")
	flag.StringVar(&runtime, "runtime", "", "guest runtime, defaults to the Docker Engine default")
	flag.StringVar(&id, "installation", "", "stable, unique installation ID, defaults to one derived from the worker socket path")
	flag.IntVar(&capacity, "capacity", 4, "maximum guests")
	flag.DurationVar(&idleTimeout, "idle-timeout", 5*time.Minute, "maximum time without guest input")
	flag.DurationVar(&sessionTimeout, "session-timeout", 15*time.Minute, "maximum duration of a guest session")
	flag.StringVar(&projectCache, "project-cache", "", "absolute path to published project mirrors")
	flag.Parse()
	if projectCache != "" {
		if !filepath.IsAbs(projectCache) {
			log.Fatal("project cache path must be absolute")
		}
		info, err := os.Stat(projectCache)
		if err != nil || !info.IsDir() {
			log.Fatal("project cache must be an existing directory")
		}
	}
	if sock == "" || capacity < 1 || capacity > 128 || strings.ContainsAny(id, " \t\n,=/") ||
		idleTimeout < time.Second || sessionTimeout < idleTimeout || sessionTimeout > time.Hour {
		log.Fatal("invalid configuration")
	}
	sock, err := filepath.Abs(sock)
	if err != nil {
		log.Fatal(err)
	}
	if id == "" {
		sum := sha256.Sum256([]byte(sock))
		id = "local-" + hex.EncodeToString(sum[:16])
	}
	dir := filepath.Dir(sock)
	if e := os.MkdirAll(dir, 0700); e != nil {
		log.Fatal(e)
	}
	info, e := os.Stat(dir)
	if e != nil || info.Mode().Perm()&0077 != 0 {
		log.Fatal("socket directory must be private (0700)")
	}
	lock, e := os.OpenFile(filepath.Join(dir, "worker-"+id+".lock"), os.O_CREATE|os.O_RDWR, 0600)
	if e != nil {
		log.Fatal(e)
	}
	if e = syscall.Flock(int(lock.Fd()), syscall.LOCK_EX|syscall.LOCK_NB); e != nil {
		log.Fatal("installation already running")
	}
	defer lock.Close()
	shutdown := make(chan struct{})
	w := &worker{
		docker: docker, image: image, runtime: runtime, installation: id, projectCache: projectCache,
		idleTimeout: idleTimeout, sessionTimeout: sessionTimeout,
		slots: make(chan struct{}, capacity), active: make(map[string]bool),
		healthy: true, shutdown: shutdown,
	}
	w.client = &http.Client{Transport: &http.Transport{
		ResponseHeaderTimeout: engineTimeout,
		DialContext: func(ctx context.Context, _, _ string) (net.Conn, error) {
			return (&net.Dialer{}).DialContext(ctx, "unix", docker)
		},
	}}
	if e = w.reconcile(); e != nil {
		log.Fatalf("Docker preflight/reconciliation: %v", e)
	}
	ctx, cancel := context.WithTimeout(context.Background(), engineTimeout)
	e = w.preflight(ctx)
	cancel()
	if e != nil {
		log.Fatalf("Docker preflight: %v", e)
	}
	go func() {
		ticker := time.NewTicker(15 * time.Second)
		defer ticker.Stop()
		for range ticker.C {
			err := w.reconcile()
			w.mu.Lock()
			w.healthy = err == nil
			w.mu.Unlock()
			if err != nil {
				log.Printf("reconciliation failed: %v", err)
			}
		}
	}()
	if status, err := os.Lstat(sock); err == nil {
		if status.Mode()&os.ModeSocket == 0 {
			log.Fatalf("worker socket path already exists and is not a socket: %s", sock)
		}
		if err := os.Remove(sock); err != nil {
			log.Fatal(err)
		}
	} else if !os.IsNotExist(err) {
		log.Fatal(err)
	}
	ln, e := net.Listen("unix", sock)
	if e != nil {
		log.Fatal(e)
	}
	defer os.Remove(sock)
	if err := os.Chmod(sock, 0600); err != nil {
		ln.Close()
		log.Fatal(err)
	}
	signals := make(chan os.Signal, 1)
	signal.Notify(signals, syscall.SIGINT, syscall.SIGTERM)
	var connections sync.Map
	var sessions sync.WaitGroup
	go func() {
		<-signals
		close(shutdown)
		ln.Close()
		connections.Range(func(connection, _ any) bool {
			connection.(net.Conn).Close()
			return true
		})
	}()
	log.Printf("worker listening on %s installation=%s capacity=%d", sock, id, capacity)
	for {
		c, e := ln.Accept()
		if e != nil {
			break
		}
		connections.Store(c, true)
		select {
		case <-shutdown:
			c.Close()
			connections.Delete(c)
			continue
		default:
		}
		sessions.Add(1)
		go func() {
			defer sessions.Done()
			defer connections.Delete(c)
			w.serve(c)
		}()
	}
	finished := make(chan struct{})
	go func() {
		sessions.Wait()
		close(finished)
	}()
	select {
	case <-finished:
	case <-time.After(15 * time.Second):
		log.Print("shutdown timed out; labelled containers will be reconciled at startup")
	}
	w.mu.Lock()
	n := len(w.active)
	w.mu.Unlock()
	log.Printf("worker shutting down with %d active sessions", n)
}
