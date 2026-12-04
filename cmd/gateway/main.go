// Gateway exposes anonymous SSH shells and public downloads on loopback.
package main

import (
	"context"
	"flag"
	"log"
	"net"
	"os"
	"os/signal"
	"syscall"

	"golang.org/x/crypto/ssh"
)

func main() {
	var address, key, sock, assetDir string
	var capacity int
	flag.StringVar(&address, "listen", "127.0.0.1:2222", "loopback address")
	flag.StringVar(&key, "host-key", "", "Ed25519 private host key")
	flag.StringVar(&sock, "worker-socket", "", "private worker socket")
	flag.StringVar(&assetDir, "assets-dir", "", "public asset directory for read-only SFTP")
	flag.IntVar(&capacity, "capacity", 16, "maximum concurrent SSH connections")
	flag.Parse()

	host, _, err := net.SplitHostPort(address)
	if err != nil || net.ParseIP(host) == nil || !net.ParseIP(host).IsLoopback() {
		log.Fatal("listen address must be an IP loopback address")
	}
	raw, err := os.ReadFile(key)
	if err != nil {
		log.Fatal(err)
	}
	signer, err := ssh.ParsePrivateKey(raw)
	if err != nil || signer.PublicKey().Type() != ssh.KeyAlgoED25519 {
		log.Fatal("host key must be an unencrypted Ed25519 private key")
	}
	if sock == "" || capacity < 1 || capacity > 128 {
		log.Fatal("worker socket and a connection capacity between 1 and 128 are required")
	}
	var downloads *downloadService
	if assetDir != "" {
		downloads, err = loadDownloads(assetDir)
		if err != nil {
			log.Fatalf("public assets: %v", err)
		}
	}
	conf := &ssh.ServerConfig{NoClientAuth: true}
	conf.AddHostKey(signer)
	ln, err := net.Listen("tcp", address)
	if err != nil {
		log.Fatal(err)
	}
	log.Printf("host key %s; listening %s", ssh.FingerprintSHA256(signer.PublicKey()), ln.Addr())

	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGTERM, syscall.SIGINT)
	defer stop()
	go func() {
		<-ctx.Done()
		ln.Close()
	}()
	slots := make(chan struct{}, capacity)
	for {
		c, err := ln.Accept()
		if err != nil {
			break
		}
		select {
		case slots <- struct{}{}:
			go func() {
				defer func() { <-slots }()
				defer c.Close()
				serve(c, conf, sock, downloads)
			}()
		default:
			c.Close()
		}
	}
}
