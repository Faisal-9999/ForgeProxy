package client

import (
	"forgeproxy/internal/framing"
	"log"
	"net"
)

func Client_start(proxy_addr string, send_bytes_size int) {
	local_addr, err := net.ResolveTCPAddr("tcp", "127.0.0.1:0")

	if err != nil {
		log.Println("Err: ", err)
		return
	}

	remote_addr, err := net.ResolveTCPAddr("tcp", proxy_addr)

	if err != nil {
		log.Println("Err: ", err)
		return
	}
	
	proxy_conn, err := net.DialTCP("tcp", local_addr, remote_addr)

	if err != nil {
		log.Println("Err: ", err)
		return
	}

	defer proxy_conn.Close()

	send_bytes := make([]byte, send_bytes_size)
	var received_bytes []byte

	for i, _ := range(send_bytes) {
		if i % 2 == 0 {
			send_bytes[i] = 'A'
		} else {
			send_bytes[i] = 'B'
		}
	}

	//send bytes
	if err := framing.Writeframe(proxy_conn, send_bytes); err != nil {
		log.Println("Write to proxy failed: ", err)
		return
	}

	//close writer channel, SEND FIN
	proxy_conn.CloseWrite()

	//read payload
	received_bytes, err = framing.Readframe(proxy_conn)

	if err != nil {
		log.Println("Unexpected shutdown: ", err)
		return
	}

	//SECOND READ RECEIVES io.EOF
	_, err = framing.Readframe(proxy_conn)
	
	if len(received_bytes) != len(send_bytes) {
		log.Println("Round trip failed, mismatching number of bytes")
		return
	}

	for i, _ := range(send_bytes) {
		if send_bytes[i] != received_bytes[i] {
			log.Println("Roundtrip failed, received bytes")
			return
		}
	}

	log.Println("Roundtrip passed")
	
}