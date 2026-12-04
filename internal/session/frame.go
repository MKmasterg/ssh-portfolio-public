// Package session defines the bounded gateway-to-worker wire protocol.
package session

import (
	"bytes"
	"encoding/binary"
	"encoding/json"
	"errors"
	"io"
	"sync"
	"time"
)

const (
	Open byte = 1 + iota
	Input
	Resize
	InputEOF
	Ready
	Output
	Exit
	Error
)

// MaxDataSize is the largest terminal byte frame.
const MaxDataSize = 16 * 1024

// MaxControlSize is the largest JSON control frame.
const MaxControlSize = 1024

type OpenRequest struct {
	Version int    `json:"version"`
	Term    string `json:"term"`
	Rows    int    `json:"rows"`
	Cols    int    `json:"cols"`
}
type Size struct {
	Rows int `json:"rows"`
	Cols int `json:"cols"`
}
type ExitStatus struct {
	Code int `json:"code"`
}
type Failure struct {
	Code string `json:"code"`
}

func ValidSize(r, c int) bool { return r >= 1 && r <= 500 && c >= 1 && c <= 500 }

func ValidTerm(s string) bool {
	switch s {
	case "xterm", "xterm-256color", "screen", "screen-256color", "tmux", "tmux-256color", "linux", "vt100":
		return true
	}
	return false
}

func Decode(b []byte, v any) error {
	d := json.NewDecoder(bytes.NewReader(b))
	d.DisallowUnknownFields()
	if err := d.Decode(v); err != nil {
		return err
	}
	if d.Decode(new(any)) != io.EOF {
		return errors.New("trailing JSON")
	}
	return nil
}

func maxPayloadSize(frameType byte) int {
	if frameType == Input || frameType == Output {
		return MaxDataSize
	}
	return MaxControlSize
}

func Read(r io.Reader) (byte, []byte, error) {
	var h [5]byte
	if _, e := io.ReadFull(r, h[:]); e != nil {
		return 0, nil, e
	}
	n := binary.BigEndian.Uint32(h[1:])
	if h[0] < Open || h[0] > Error || n > uint32(maxPayloadSize(h[0])) {
		return 0, nil, errors.New("invalid frame")
	}
	b := make([]byte, n)
	_, e := io.ReadFull(r, b)
	return h[0], b, e
}

type Writer struct {
	W       io.Writer
	Timeout time.Duration
	mu      sync.Mutex
}

func (w *Writer) Send(t byte, b []byte) error {
	if t < Open || t > Error || len(b) > maxPayloadSize(t) {
		return errors.New("invalid frame")
	}
	w.mu.Lock()
	defer w.mu.Unlock()
	if output, ok := w.W.(interface{ SetWriteDeadline(time.Time) error }); ok && w.Timeout > 0 {
		if err := output.SetWriteDeadline(time.Now().Add(w.Timeout)); err != nil {
			return err
		}
	}
	var h [5]byte
	h[0] = t
	binary.BigEndian.PutUint32(h[1:], uint32(len(b)))
	if _, err := w.W.Write(h[:]); err != nil || len(b) == 0 {
		return err
	}
	_, e := w.W.Write(b)
	return e
}

func (w *Writer) JSON(t byte, v any) error {
	b, e := json.Marshal(v)
	if e != nil {
		return e
	}
	return w.Send(t, b)
}
