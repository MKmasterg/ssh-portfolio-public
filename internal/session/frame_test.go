package session

import (
	"bytes"
	"testing"
)

func TestFrame(t *testing.T) {
	var b bytes.Buffer
	w := Writer{W: &b}
	if e := w.JSON(Open, OpenRequest{1, "xterm", 24, 80}); e != nil {
		t.Fatal(e)
	}
	typ, p, e := Read(&b)
	var o OpenRequest
	if e != nil || typ != Open || Decode(p, &o) != nil || o.Cols != 80 {
		t.Fatal(typ, o, e)
	}
}
func TestRejectOversizedBeforeAllocation(t *testing.T) {
	_, _, e := Read(bytes.NewReader([]byte{Input, 0xff, 0xff, 0xff, 0xff}))
	if e == nil {
		t.Fatal("accepted oversized frame")
	}
}
func TestStrictJSON(t *testing.T) {
	var s Size
	if Decode([]byte(`{"rows":1,"cols":2,"extra":3}`), &s) == nil {
		t.Fatal("unknown field accepted")
	}
}
