// Package webterm exposes the portfolio guest terminal to a browser.
package webterm

import (
	"encoding/json"
	"errors"

	"github.com/MKmasterg/ssh-portfolio-public/internal/session"
)

const (
	// Subprotocol is the versioned WebSocket subprotocol for this adapter.
	Subprotocol = "portfolio-terminal-v1"

	ProtocolVersion = 1
	TerminalType    = "xterm-256color"

	maxInputSize = session.MaxDataSize

	defaultOutputWindow = 256 * 1024
)

type openMessage struct {
	Type    string `json:"type"`
	Version int    `json:"version"`
	Term    string `json:"term"`
	Rows    int    `json:"rows"`
	Cols    int    `json:"cols"`
}

type resizeMessage struct {
	Type string `json:"type"`
	Rows int    `json:"rows"`
	Cols int    `json:"cols"`
}

type ackMessage struct {
	Type  string `json:"type"`
	Bytes int    `json:"bytes"`
}

type readyMessage struct {
	Type string `json:"type"`
}

type exitMessage struct {
	Type string `json:"type"`
	Code int    `json:"code"`
}

type errorMessage struct {
	Type string `json:"type"`
	Code string `json:"code"`
}

const (
	codeBusy        = "busy"
	codeUnavailable = "unavailable"
	codeProtocol    = "protocol"
	codeTimeout     = "timeout"
	codeEnded       = "ended"
)

var errProtocol = errors.New("invalid message")

func messageType(data []byte) (string, error) {
	var v struct {
		Type string `json:"type"`
	}
	if err := json.Unmarshal(data, &v); err != nil || v.Type == "" {
		return "", errProtocol
	}
	return v.Type, nil
}

// decodeOpen validates the first client message.
func decodeOpen(data []byte) (session.OpenRequest, error) {
	var m openMessage
	if len(data) > session.MaxControlSize || session.Decode(data, &m) != nil || m.Type != "open" ||
		m.Version != ProtocolVersion || m.Term != TerminalType || !session.ValidSize(m.Rows, m.Cols) {
		return session.OpenRequest{}, errProtocol
	}
	return session.OpenRequest{Version: m.Version, Term: m.Term, Rows: m.Rows, Cols: m.Cols}, nil
}

func decodeResize(data []byte) (session.Size, error) {
	var m resizeMessage
	if len(data) > session.MaxControlSize || session.Decode(data, &m) != nil || m.Type != "resize" ||
		!session.ValidSize(m.Rows, m.Cols) {
		return session.Size{}, errProtocol
	}
	return session.Size{Rows: m.Rows, Cols: m.Cols}, nil
}

func decodeAck(data []byte) (int, error) {
	var m ackMessage
	if len(data) > session.MaxControlSize || session.Decode(data, &m) != nil || m.Type != "ack" || m.Bytes <= 0 {
		return 0, errProtocol
	}
	return m.Bytes, nil
}

func encode(v any) []byte {
	b, err := json.Marshal(v)
	if err != nil {
		panic(err)
	}
	return b
}
