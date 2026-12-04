package main

import (
	"bytes"
	"context"
	"encoding/binary"
	"errors"
	"io"
	"io/fs"
	"net"
	"os"
	"path"
	"strings"
	"time"

	"github.com/pkg/sftp"
	"golang.org/x/crypto/ssh"
)

const (
	responseLimit = 8 << 20
	maxHandles    = 8
	maxPending    = 64
	maxPacket     = 64 << 10
	downloadIdle  = 15 * time.Second
	downloadTotal = 60 * time.Second
)

type readOnlyCatalog struct {
	service *downloadService
	handles chan struct{}
}

func (c readOnlyCatalog) lookup(name string) (publicFile, error) {
	switch name {
	case "/":
		return publicFile{name: "/", dir: true}, nil
	case "/assets":
		return publicFile{name: "assets", dir: true}, nil
	}
	for _, file := range c.service.files {
		if name == "/assets/"+file.name {
			return file, nil
		}
	}
	return publicFile{}, fs.ErrNotExist
}

func (c readOnlyCatalog) RealPath(name string) (string, error) {
	name = path.Clean("/" + strings.TrimPrefix(name, "/"))
	_, err := c.lookup(name)
	return name, err
}

func (c readOnlyCatalog) open() bool {
	select {
	case c.handles <- struct{}{}:
		return true
	default:
		return false
	}
}

type assetReader struct {
	*bytes.Reader
	handles chan struct{}
}

func (r assetReader) Close() error { <-r.handles; return nil }

func (c readOnlyCatalog) Fileread(r *sftp.Request) (io.ReaderAt, error) {
	f, err := c.lookup(r.Filepath)
	if err != nil {
		return nil, err
	}
	if f.dir || r.Pflags().Excl {
		return nil, fs.ErrPermission
	}
	if !c.open() {
		return nil, sftp.ErrSSHFxFailure
	}
	return assetReader{bytes.NewReader(f.data), c.handles}, nil
}

func (c readOnlyCatalog) Filewrite(*sftp.Request) (io.WriterAt, error) {
	return nil, fs.ErrPermission
}

func (c readOnlyCatalog) Filecmd(*sftp.Request) error { return fs.ErrPermission }

type catalogListing []os.FileInfo

func (l catalogListing) ListAt(out []os.FileInfo, offset int64) (int, error) {
	if offset < 0 || offset >= int64(len(l)) {
		return 0, io.EOF
	}
	n := copy(out, l[offset:])
	if n < len(out) {
		return n, io.EOF
	}
	return n, nil
}

type openListing struct {
	catalogListing
	handles chan struct{}
}

func (l openListing) Close() error { <-l.handles; return nil }

func (c readOnlyCatalog) Filelist(r *sftp.Request) (sftp.ListerAt, error) {
	f, err := c.lookup(r.Filepath)
	if err != nil {
		return nil, err
	}
	switch r.Method {
	case "Stat", "Lstat":
		return catalogListing{f}, nil
	case "List":
		if !f.dir {
			return nil, fs.ErrNotExist
		}
		if !c.open() {
			return nil, sftp.ErrSSHFxFailure
		}
		entries := catalogListing{publicFile{name: "assets", dir: true}}
		if r.Filepath == "/assets" {
			entries = catalogListing{c.service.files[0], c.service.files[1]}
		}
		return openListing{entries, c.handles}, nil
	default:
		return nil, fs.ErrPermission
	}
}

func (s *downloadService) serve(ch ssh.Channel, raw net.Conn) {
	ctx, cancel := context.WithTimeout(context.Background(), downloadTotal)
	defer cancel()
	closeOnTimeout := context.AfterFunc(ctx, func() { raw.Close() })
	defer closeOnTimeout()
	stream := &downloadStream{
		wire: ch, raw: raw, ctx: ctx, pending: make(chan struct{}, maxPending),
		budget: responseLimit,
	}
	stream.touch()
	catalog := readOnlyCatalog{s, make(chan struct{}, maxHandles)}
	server := sftp.NewRequestServer(stream, sftp.Handlers{
		FileGet: catalog, FilePut: catalog, FileCmd: catalog, FileList: catalog,
	})
	if err := server.Serve(); err == nil || errors.Is(err, io.EOF) || errors.Is(err, io.ErrUnexpectedEOF) {
		sendExit(ch, raw, 0, "")
	}
}

// RequestServer reads one length header followed by its body and writes one
// response at a time. Count whole frames across these separate I/O operations.
type downloadStream struct {
	wire         io.ReadWriter
	raw          net.Conn
	ctx          context.Context
	pending      chan struct{}
	inputLeft    int
	responseLeft int
	budget       int
}

func (s *downloadStream) touch() {
	deadline, _ := s.ctx.Deadline()
	idle := time.Now().Add(downloadIdle)
	if idle.Before(deadline) {
		deadline = idle
	}
	s.raw.SetDeadline(deadline)
}

func (s *downloadStream) Close() error { return s.raw.Close() }

func (s *downloadStream) reject() (int, error) {
	s.Close()
	return 0, errors.New("download protocol limit exceeded")
}

func (s *downloadStream) Read(p []byte) (int, error) {
	if len(p) == 0 {
		return 0, nil
	}
	if s.inputLeft == 0 {
		select {
		case s.pending <- struct{}{}:
		case <-s.ctx.Done():
			return 0, s.ctx.Err()
		}
		if len(p) != 4 {
			return s.reject()
		}
		n, err := io.ReadFull(s.wire, p)
		if err != nil {
			return n, err
		}
		length := binary.BigEndian.Uint32(p)
		if length < 5 || length > maxPacket {
			return s.reject()
		}
		s.inputLeft = int(length)
		return n, nil
	}
	n, err := s.wire.Read(p[:min(len(p), s.inputLeft)])
	s.inputLeft -= n
	if s.inputLeft == 0 {
		s.touch()
	}
	return n, err
}

func (s *downloadStream) Write(p []byte) (int, error) {
	if s.responseLeft == 0 {
		if len(p) < 4 {
			return s.reject()
		}
		length := binary.BigEndian.Uint32(p[:4])
		if length > uint32(s.budget) {
			return s.reject()
		}
		s.budget -= int(length)
		s.responseLeft = 4 + int(length)
	}
	if len(p) > s.responseLeft {
		return s.reject()
	}
	n, err := s.wire.Write(p)
	if err != nil || n != len(p) {
		s.Close()
		if err == nil {
			err = io.ErrShortWrite
		}
		return n, err
	}
	s.responseLeft -= n
	if s.responseLeft == 0 {
		select {
		case <-s.pending:
		default:
			return s.reject()
		}
		s.touch()
	}
	return n, nil
}
