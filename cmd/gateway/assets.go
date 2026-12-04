package main

import (
	"bytes"
	"errors"
	"fmt"
	"image/jpeg"
	"io"
	"io/fs"
	"os"
	"syscall"
	"time"
)

const assetLimit = 2 << 20

// downloadService holds the two approved files and the separate download
// concurrency cap.
type downloadService struct {
	files [2]publicFile
	slots chan struct{}
}

func loadDownloads(dir string) (*downloadService, error) {
	root, err := os.OpenRoot(dir)
	if err != nil {
		return nil, err
	}
	defer root.Close()
	service := &downloadService{slots: make(chan struct{}, 4)}
	for i, name := range []string{"cv.pdf", "portrait.jpg"} {
		data, err := readAsset(root, name)
		if err != nil {
			return nil, fmt.Errorf("%s: %w", name, err)
		}
		service.files[i] = publicFile{name: name, data: data}
	}
	if !bytes.HasPrefix(service.files[0].data, []byte("%PDF-")) {
		return nil, errors.New("cv.pdf is not a PDF")
	}
	portrait, err := jpeg.DecodeConfig(bytes.NewReader(service.files[1].data))
	if err != nil || portrait.Width < 1 || portrait.Height < 1 || max(portrait.Width, portrait.Height) > 1200 {
		return nil, errors.New("portrait.jpg must be a JPEG of at most 1200 pixels per side")
	}
	return service, nil
}

func readAsset(root *os.Root, name string) ([]byte, error) {
	before, err := root.Lstat(name)
	if err != nil {
		return nil, err
	}
	if !before.Mode().IsRegular() || before.Size() < 1 || before.Size() > assetLimit {
		return nil, errors.New("expected a regular file of at most 2 MiB")
	}
	// Nonblocking open also avoids waiting if the file is replaced by a FIFO.
	f, err := root.OpenFile(name, os.O_RDONLY|syscall.O_NONBLOCK, 0)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	after, err := f.Stat()
	if err != nil {
		return nil, err
	}
	if !os.SameFile(before, after) {
		return nil, errors.New("asset changed while opening")
	}
	data, err := io.ReadAll(io.LimitReader(f, assetLimit+1))
	if err != nil {
		return nil, err
	}
	if len(data) == 0 || len(data) > assetLimit {
		return nil, errors.New("asset changed size while reading")
	}
	return data, nil
}

type publicFile struct {
	name string
	data []byte
	dir  bool
}

func (f publicFile) Name() string       { return f.name }
func (f publicFile) Size() int64        { return int64(len(f.data)) }
func (f publicFile) IsDir() bool        { return f.dir }
func (f publicFile) ModTime() time.Time { return time.Unix(0, 0) }
func (f publicFile) Sys() any           { return nil }
func (f publicFile) Mode() fs.FileMode {
	if f.dir {
		return fs.ModeDir | 0555
	}
	return 0444
}
