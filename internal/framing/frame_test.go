package framing

import (
	"bytes"
	"encoding/binary"
	"io"
	"testing"
)

func read_writer(payload []byte) bool {
	w := new(bytes.Buffer)
	
	Writeframe(w, payload)
	
	var r io.Reader = bytes.NewBuffer(w.Bytes())
	bytes_read, err := Readframe(r)

	if err != nil {
		return true
	}

	if bytes.Equal(bytes_read, payload) {
		return false
	} else {
		return true
	}
}

func TestRoundTrip(t *testing.T) {
	if read_writer([]byte("JOE MAMA")) {
		t.Errorf("Round trip fail")
	}
}

func TestReadZeroHeader(t *testing.T) {
	var reader io.Reader = bytes.NewBuffer([]byte{0x00, 0x00, 0x00, 0x00})

	if bytes, err := Readframe(reader); len(bytes) != 0 || err != nil {
		t.Error("Zeroed Header read failed: ", err)
	}
}

//EMPTY PAYLOADS ARE ACCEPTED 
func TestWriteFrameEmptyPayload(t *testing.T) {
	payload := make([]byte, 0)

	w := new(bytes.Buffer)

	if err := Writeframe(w, payload); err != nil {
		t.Errorf("%v", err)
	}

	if !bytes.Equal(w.Bytes(), []byte{0x00, 0x00, 0x00, 0x00}) {
		t.Errorf("Empty payload test failed")
	}
}

func TestBackToBackFrames(t *testing.T) {
	w := new(bytes.Buffer)

	if err := Writeframe(w, []byte("A")); err != nil {
		t.Errorf("BACK TO BACK FAIL")
	}
	
	if err := Writeframe(w, []byte("BB")); err != nil {
		t.Errorf("BACK TO BACK FAIL")
	}

	if n, err := Readframe(w); err != nil || len(n) != 1 {
		t.Errorf("BACK TO BACK FAIL: %d", len(n))
	}
	
	if n, err := Readframe(w); err != nil || len(n) != 2 {
		t.Errorf("BACK TO BACK FAIL: %d", len(n))
	}

	if w.Len() != 0 {
		t.Errorf("Back to back read fail")
	}
}

func TestMaxFrameOverflowBytesWrite(t *testing.T) {
	payload := make([]byte, MaxFrame+1)

	w := new(bytes.Buffer)

	if err := Writeframe(w, payload); err != ErrFrameTooLarge || w.Len() != 0{
		t.Error("Payload bytes crossed limit: ", err)
	}
}

func TestReadOneBytePayload(t *testing.T) {
	var reader io.Reader = bytes.NewBuffer([]byte{0x00, 0x00, 0x00, 0x01, 0x45})

	if n, err := Readframe(reader); len(n) != 1 || err != nil {
		t.Error("One byte payload read failed")
	}
}

func TestReadHeaderSizeOverflow(t *testing.T) {
	header := make([]byte, 4)

	binary.BigEndian.PutUint32(header, MaxFrame + 1)
	var reader io.Reader = bytes.NewBuffer([]byte(header))

	if _, err := Readframe(reader); err != ErrFrameTooLarge {
		t.Error("Header size overflow check failed: ", err)
	}
}

func TestReadLyingHeader(t *testing.T) {
	var reader io.Reader = bytes.NewBuffer([]byte{0x00, 0x00, 0x00, 0x10, 0x01, 0x02})

	if _, err := Readframe(reader); err != ErrTruncatedFrame {
		t.Error("Truncated frame check failed: ", err)
	}

	var r io.Reader = bytes.NewBuffer([]byte{0x00, 0x00})

	if n, _ := Readframe(r); len(n) != 0 {
		t.Error("Truncated header check failed: ", len(n))
	}
}

func TestWriteOneBytePayload(t *testing.T) {
	payload := make([]byte, 1)
	payload[0] = 'h'

	w := new(bytes.Buffer)

	Writeframe(w, payload)

	if len(w.Bytes()) != 5 {
		t.Errorf("One byte payload test failed")
	}
}

func TestMaxFrameBytesWrite(t *testing.T) {
	payload := make([]byte, MaxFrame)

	w := new(bytes.Buffer)

	if err := Writeframe(w, payload); err != nil {
		t.Errorf("%v", err)
	}
}

func TestShortWrite(t *testing.T) {
	message := "Hello"

	w := new(bytes.Buffer)

	Writeframe(w, []byte(message))

	size := binary.BigEndian.Uint32(w.Bytes()[:4])

	if size != uint32(len(message)) {
		t.Errorf("Header length mismatch")
	}

	if len(w.Bytes()) != (len(message) + 4) {
		t.Errorf("Payload size mismatch")
	}

	if string(w.Bytes()[4:]) != message {
		t.Errorf("Message mismatch")
	}
}

func TestReadEmptyFrame(t *testing.T) {

	var reader io.Reader = bytes.NewBuffer(nil)

	if n, err := Readframe(reader); err == ErrTruncatedFrame || len(n) != 0 || err == nil {
		t.Error("Empty read test failed: ", err)
	}
}