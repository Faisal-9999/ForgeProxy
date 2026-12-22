package backend

import (
	"errors"
	"log"
	"net"
)

const echoBufferSize = 32 * 1024

// ServeEcho accepts TCP connections on ln and echoes all bytes back until EOF.
func ServeEcho(ln *net.TCPListener) error {
	for {
		conn, err := ln.AcceptTCP()
		if err != nil {
			if errors.Is(err, net.ErrClosed) {
				return nil
			}
			log.Println("backend accept error:", err)
			continue
		}

		go handleEcho(conn)
	}
}

func handleEcho(conn *net.TCPConn) {
	defer conn.Close()

	buf := make([]byte, echoBufferSize)
	for {
		n, readErr := conn.Read(buf)
		if n > 0 {
			if _, writeErr := conn.Write(buf[:n]); writeErr != nil {
				return
			}
		}

		if readErr != nil {
			return
		}
	}
}
