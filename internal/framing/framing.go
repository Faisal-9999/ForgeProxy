package framing

import (
	"encoding/binary"
	"errors"
	"io"
)

const MaxFrame = 16000000
var (
	ErrFrameTooLarge  error = errors.New("FRAME IS OVER THE MAXIMUM SIZE")
	ErrTruncatedFrame error = errors.New("INCOMPLETE FRAME")
)

func Readframe(r io.Reader) ([]byte, error) {
	header := make([]byte, 4)
	header_bytes_read := 0

	for header_bytes_read < 4 {
		n, err := r.Read(header[header_bytes_read:])

		header_bytes_read += n

		if err != nil {

			if err == io.EOF && header_bytes_read == 0 {
				return []byte{}, io.EOF
			}

			if err == io.EOF && header_bytes_read < 4 {
				return []byte{}, ErrTruncatedFrame
			}

			return []byte{}, err
		}
	}

	payload_length := binary.BigEndian.Uint32(header)

	if payload_length > MaxFrame {
		return header, ErrFrameTooLarge
	}

	if payload_length == 0 {
		return []byte{}, nil
	}

	payload_bytes := make([]byte, payload_length)
	payload_bytes_read := 0

	for payload_bytes_read < int(payload_length) {
		n, err := r.Read(payload_bytes[payload_bytes_read:])

		payload_bytes_read += n

		if err != nil {

			if err == io.EOF && payload_bytes_read == 0 {
				return []byte{}, ErrTruncatedFrame
			}

			if err == io.EOF && payload_bytes_read < int(payload_length) {
				return []byte{}, ErrTruncatedFrame
			}

			return []byte{}, err
		}
	}

	return payload_bytes, nil
}

func Writeframe(w io.Writer, payload []byte) error {
	FRAME_TOO_LARGE := false
	EMPTY_PAYLOAD := false

	if len(payload) > MaxFrame {
		return ErrFrameTooLarge
	}

	if len(payload) == 0 {
		EMPTY_PAYLOAD = true
	}

	header := make([]byte, 4)

	if FRAME_TOO_LARGE || EMPTY_PAYLOAD {
		header[0] = 0x00
		header[1] = 0x00
		header[2] = 0x00
		header[3] = 0x00
	} else {
		binary.BigEndian.PutUint32(header, uint32(len(payload)))
	}

	n, err := w.Write(header)
	if err != nil {
		return err
	}

	if FRAME_TOO_LARGE {
		return ErrFrameTooLarge
	}

	payload_bytes_sent := 0

	n, err = w.Write(payload)

	payload_bytes_sent += n

	if err != nil {
		return err
	}

	return nil
}
