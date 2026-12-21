package proxy

import (
	"io"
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

	const BUFFER_SIZE int = 1024

	buffer := make([]byte, BUFFER_SIZE)
	bytes_written := 0
	bytes_read := 0
	//NEED TO ADD CONNECTION CLOSING CODE
	
	for {
		n_read, src_err := src.Read(buffer[bytes_read % BUFFER_SIZE:])
		bytes_read += n_read

		if n_read > 0 {
			n_written, dst_err := dst.Write(buffer[bytes_written % BUFFER_SIZE:])

			bytes_written += n_written

			//SINCE WRITE SIDE CAN'T HIT AN IO.EOF in the case of a closed connection
			//IT CAN EITHER GET AN ECONNRESET OR AN EPIPE I NEED TO CHECK != nil so as long
			//as there's an error I just kill both connections
			if dst_err != nil {
				log.Println("Err: ", dst_err)
				src.CloseWrite()
				dst.CloseWrite()
				return
			}
		}

		if src_err != io.EOF && src_err != nil {
			log.Println("Err: ", src_err)
			src.CloseWrite()
			dst.CloseWrite()
			return
		}

		if src_err == io.EOF {
			dst.CloseWrite()
			return
		}
	}
}
//THIS WILL BE THE FUNCTION FOR BACKEND -> CLIENT AND CLIENT TO BACKEND
//DEPENDING ON WHAT I WANT TO COPY AND WRITE TO IN EACH INSTANCE OF THE 
//FUNCTION I WILL SWAP THE SOURCE AND DESTINATON
//I THINK I NEED TO DO MORE RESEARCH INTO THE TEARDOWN SEQUENCE AND WHAT
//INITATED WHO IS TEARING THINGS DOWN

//INITIAL IMPLEMENTATION WAS REUSING CLEAN BUFFER FOR EACH WRITE AND READ
//BUT WAS TOO COSTLY DUE TO TOO MANY CACHE MISSES ADN GC OVERHEAD INTORDUCED 
//DURING RUNTIME
