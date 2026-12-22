package proxy

import (
	"forgeproxy/internal/framing"
	"log"
	"net"
	"sync"
)

func Listen(listener_address, backend_address *string) error {
	local_addr, err := net.ResolveTCPAddr("tcp", *listener_address)

	if err != nil {
		return err
	}
	
	listen_conn, err := net.ListenTCP("tcp", local_addr)

	if err != nil {
		log.Fatal("Failed to start listening socket: ", err)
	}

	defer listen_conn.Close()

	for {
		client_conn, err := listen_conn.Accept() 

		if err != nil {
			log.Println(err)
		}

		client_tcp_conn, is_TCP := client_conn.(*net.TCPConn) 

		if !is_TCP {
			log.Println("Connection is not TCP")
			continue
		}

		go handle_connection(client_tcp_conn, backend_address)
	}

	return nil
}

func handle_connection(client_conn *net.TCPConn, backend_address *string) {
	defer client_conn.Close()
	
	local_addr, err := net.ResolveTCPAddr("tcp", "127.0.0.1:0")

	if err != nil {
		log.Println(err)
		return
	}

	backend_addr, err := net.ResolveTCPAddr("tcp", *backend_address)

	if err != nil {
		log.Println(err)
		return
	}
	
	backend_conn, err := net.DialTCP("tcp", local_addr, backend_addr)

	if err != nil {
		log.Println(err)
		return
	}

	defer backend_conn.Close()

	var wg sync.WaitGroup
	wg.Add(2)

	go copy_routine(client_conn, backend_conn, &wg)
	go copy_routine(backend_conn, client_conn, &wg)

	wg.Wait()
}

func copy_routine(src, dst *net.TCPConn, wg *sync.WaitGroup) {
	defer wg.Done()
	
	for {
		received_bytes, err := framing.Readframe(src)

		if err != nil {
			log.Println("Err: ", err)
			dst.CloseWrite()
			return
		}

		err = framing.Writeframe(dst, received_bytes)

		if err != nil {
			log.Println("Err: ", err)
			return
		}
	}
}