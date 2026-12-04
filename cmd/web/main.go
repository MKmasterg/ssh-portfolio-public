// Web serves the browser connection guide and terminal on loopback, optionally behind a proxy.
package main

import (
	"context"
	"errors"
	"flag"
	"log"
	"net"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/MKmasterg/ssh-portfolio-public/internal/webterm"
)

func main() {
	var (
		listen     string
		trustProxy bool
		origin     string
		sshAddress string
		hostKey    string
		sshHost    string
		sshPort    int
		sessions   int
		perSource  int
		attempts   int
		window     int
		setup      time.Duration
		ack        time.Duration
		write      time.Duration
	)
	flag.StringVar(&listen, "listen", "127.0.0.1:8080", "loopback HTTP address")
	flag.BoolVar(&trustProxy, "trust-loopback-proxy", false, "accept a public HTTPS origin and trust X-Real-IP from the loopback reverse proxy")
	flag.StringVar(&origin, "origin", "", "exact browser origin, defaults to http://<listen>")
	flag.StringVar(&sshAddress, "ssh-address", "127.0.0.1:2222", "loopback SSH gateway address")
	flag.StringVar(&hostKey, "ssh-host-key", "", "gateway public host key file")
	flag.StringVar(&sshHost, "ssh-host", "", "SSH address shown in the guide, defaults to the listen host")
	flag.IntVar(&sshPort, "ssh-port", 2222, "SSH port shown in the guide")
	flag.IntVar(&sessions, "sessions", 2, "maximum concurrent browser sessions")
	flag.IntVar(&perSource, "per-source", 2, "maximum concurrent browser sessions per source")
	flag.IntVar(&attempts, "attempts-per-minute", 30, "maximum WebSocket attempts per source per minute")
	flag.IntVar(&window, "output-window", 256*1024, "unacknowledged terminal output bytes")
	flag.DurationVar(&setup, "setup-timeout", 20*time.Second, "maximum time to start a session")
	flag.DurationVar(&ack, "ack-timeout", 10*time.Second, "maximum wait for an output acknowledgment")
	flag.DurationVar(&write, "write-timeout", 10*time.Second, "maximum time for one socket write")
	flag.Parse()

	host, port, err := net.SplitHostPort(listen)
	if err != nil || port == "" {
		log.Fatal("listen must be an IP loopback address and port")
	}
	ip := net.ParseIP(host)
	if ip == nil || !ip.IsLoopback() {
		log.Fatal("listen address must be an IP loopback address")
	}
	if origin == "" {
		origin = "http://" + listen
	}
	if sshHost == "" {
		sshHost = host
	}
	if hostKey == "" {
		log.Fatal("SSH host key file is required")
	}

	server, err := webterm.New(webterm.Config{
		SSHAddress:         sshAddress,
		HostKey:            hostKey,
		Origin:             origin,
		TrustLoopbackProxy: trustProxy,
		SSHHost:            sshHost,
		SSHPort:            sshPort,
		MaxSessions:        sessions,
		MaxPerSource:       perSource,
		AttemptsPerMinute:  attempts,
		OutputWindow:       window,
		SetupTimeout:       setup,
		AckTimeout:         ack,
		WriteTimeout:       write,
	})
	if err != nil {
		log.Fatalf("configuration: %v", err)
	}
	defer server.Close()

	httpServer := &http.Server{
		Addr:              listen,
		Handler:           server,
		ReadHeaderTimeout: 5 * time.Second,
		IdleTimeout:       60 * time.Second,
		MaxHeaderBytes:    16 << 10,
	}
	ln, err := net.Listen("tcp", listen)
	if err != nil {
		log.Fatal(err)
	}
	log.Printf("web terminal listening on %s origin=%s", ln.Addr(), origin)
	serveErr := make(chan error, 1)
	go func() {
		serveErr <- httpServer.Serve(ln)
	}()

	signals, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	select {
	case <-signals.Done():
	case err = <-serveErr:
		if !errors.Is(err, http.ErrServerClosed) {
			log.Fatal(err)
		}
	}
	server.Close()
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	if err := httpServer.Shutdown(ctx); err != nil {
		log.Printf("shutdown: %v", err)
	}
}
