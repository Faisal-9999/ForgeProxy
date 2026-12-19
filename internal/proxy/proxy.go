package proxy

import (
	"log"
	"net"
)

func Proxy_start() {
	local_addr, err := net.ResolveTCPAddr("tcp", "127.0.0.1:8080")

	if err != nil {
		log.Fatal("Failed to resolve local address for listener: ", err)
	}
	
	listen_conn, err := net.ListenTCP("tcp", local_addr)

	if err != nil {
		log.Fatal("Failed to start listening socket: ", err)
	}

	for {
		client_conn, err := listen_conn.Accept() 

		if err != nil {
			log.Println(err)
		}

		client_tcp_conn, is_TCP := client_conn.(*net.TCPConn) 

		if !is_TCP {
			log.Println("Connection is not TCP")
		}

		go handle_connection(client_tcp_conn)
	}
}

func handle_connection(client_conn *net.TCPConn) {
	//CODE FOR DIALING THE BACKEND AND
	//CREATING THE TWO COMMUNICATING LOOPS
	//BETWEEN THE client_conn and the backend_conn
}
