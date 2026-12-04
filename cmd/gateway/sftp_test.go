package main

import (
	"bytes"
	"context"
	"encoding/binary"
	"io"
	"io/fs"
	"net"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/pkg/sftp"
)

func TestCatalogPermissionsAndHandles(t *testing.T) {
	service, err := loadDownloads("../../assets")
	if err != nil {
		t.Fatal(err)
	}
	catalog := readOnlyCatalog{service, make(chan struct{}, maxHandles)}
	if _, err := catalog.lookup("/portfolio/about.txt"); err != fs.ErrNotExist {
		t.Fatalf("unexpected result outside the catalog: %v", err)
	}
	if err := catalog.Filecmd(nil); err != fs.ErrPermission {
		t.Fatalf("expected write refusal, got %v", err)
	}
	var handles []io.Closer
	for i := 0; i < maxHandles; i++ {
		list, err := catalog.Filelist(&sftp.Request{Method: "List", Filepath: "/assets"})
		if err != nil {
			t.Fatal(err)
		}
		handles = append(handles, list.(io.Closer))
	}
	request := &sftp.Request{Filepath: "/assets/cv.pdf"}
	if _, err := catalog.Fileread(request); err == nil {
		t.Fatal("opened a ninth handle")
	}
	if err := handles[0].Close(); err != nil {
		t.Fatal(err)
	}
	file, err := catalog.Fileread(request)
	if err != nil {
		t.Fatal(err)
	}
	file.(io.Closer).Close()
	for _, handle := range handles[1:] {
		handle.Close()
	}
}

func TestAssetLoaderRefusesSymlink(t *testing.T) {
	dir := t.TempDir()
	target, err := filepath.Abs("../../assets/cv.pdf")
	if err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(target, filepath.Join(dir, "cv.pdf")); err != nil {
		t.Fatal(err)
	}
	if _, err := loadDownloads(dir); err == nil {
		t.Fatal("loaded a symlink")
	}
}

func TestDownloadStreamLimits(t *testing.T) {
	t.Run("incoming length", func(t *testing.T) {
		buf := bytes.NewBuffer(binary.BigEndian.AppendUint32(nil, maxPacket+1))
		stream := makeTestStream(t, buf)
		if _, err := stream.Read(make([]byte, 4)); err == nil {
			t.Fatal("accepted a packet larger than the limit")
		}
	})
	t.Run("response budget", func(t *testing.T) {
		var buf bytes.Buffer
		stream := makeTestStream(t, &buf)
		header := binary.BigEndian.AppendUint32(nil, uint32(stream.budget+1))
		if _, err := stream.Write(header); err == nil || buf.Len() != 0 {
			t.Fatal("wrote a response exceeding the budget")
		}
	})
	t.Run("pending requests", func(t *testing.T) {
		packet := binary.BigEndian.AppendUint32(nil, 5)
		packet = append(packet, make([]byte, 5)...)
		buf := bytes.NewBuffer(bytes.Repeat(packet, maxPending+1))
		stream := makeTestStream(t, buf)
		for i := 0; i < maxPending; i++ {
			if _, err := stream.Read(make([]byte, 4)); err != nil {
				t.Fatal(err)
			}
			if _, err := io.ReadFull(stream, make([]byte, 5)); err != nil {
				t.Fatal(err)
			}
		}
		ctx, cancel := context.WithCancel(stream.ctx)
		stream.ctx = ctx
		cancel()
		if _, err := stream.Read(make([]byte, 4)); err == nil || buf.Len() != len(packet) {
			t.Fatal("read another request while the queue was full")
		}
	})
}

func makeTestStream(t *testing.T, wire io.ReadWriter) *downloadStream {
	t.Helper()
	raw, peer := net.Pipe()
	t.Cleanup(func() { raw.Close(); peer.Close() })
	ctx, cancel := context.WithTimeout(context.Background(), time.Second)
	t.Cleanup(cancel)
	return &downloadStream{wire: wire, raw: raw, ctx: ctx, pending: make(chan struct{}, maxPending), budget: responseLimit}
}
