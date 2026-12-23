package backend

import (
	"errors"
	"io"
	"log"
	"net"
)

const echoBufferSize = 32 * 1024

func Serve (ln *net.TCPListener, clientChan chan *net.TCPConn, errChan chan error) {
	defer close(clientChan)
	defer close(errChan)
	
	for {
		conn, err := ln.AcceptTCP()
		if err != nil {
			if errors.Is(err, net.ErrClosed) {
				errChan <- err
				return
			}
			log.Println("backend accept error:", err)
			continue
		}

		clientChan <- conn
	}
}

// ServeEcho accepts TCP connections on ln and echoes all bytes back until EOF.
func ServeEcho(ln *net.TCPListener) error {
	error_channel := make(chan error, 1)
	client_channel := make(chan *net.TCPConn, 32)
	
	go Serve(ln, client_channel, error_channel)

	for client := range(client_channel) {
		go handleEcho(client)
	}

	return <- error_channel
}

func ServeDrainThenReply(ln *net.TCPListener) error {
	error_channel := make(chan error, 1)
	client_channel := make(chan *net.TCPConn, 32)
	
	go Serve(ln, client_channel, error_channel)

	for client := range(client_channel) {
		go handleDrainThenReply(client)
	}

	return <- error_channel
}

//IN THE CASE THAT WE GET AN io.EOF from the proxy
//we send back an "OK" message and if we dont get an io.EOF
//and if we hit any other error while reading we just return and close()
//in which case a FIN or a RST may get sent back depending on whether 
//there are bytes 
func handleDrainThenReply(backendConn *net.TCPConn) {
	defer backendConn.Close()

	drain_buffer := make([]byte, 1024)
	send_message := "OK"
	
	for {
		_, err := backendConn.Read(drain_buffer)

		if err != nil {
			if err == io.EOF {
				break
			}

			return
		}
	}

	if _, err := backendConn.Write([]byte(send_message)); err != nil {
		log.Println("Error draining: ", err)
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
