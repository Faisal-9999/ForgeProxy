package backend

import (
	"log"
	"net"
)

//THIS WILL CONTAIN ALL THE BACKEND CODE FOR REPLYING TO USER AND HANDLING
//COMMUNICATION ON THE BACKEND SIDE OF THINGS


func Backend_start(backend_addr *string) {
	local_addr, err := net.ResolveTCPAddr("tcp", *backend_addr)

	if err != nil {
		log.Println("Error resolving local address for backend: ", err)
		return
	}
	
	fd_backend, err := net.ListenTCP("tcp", local_addr)

	if err != nil {
		log.Println("Error creating listeneer for backend: ", err)
		return
	}

	for {
		client_conn, err := fd_backend.AcceptTCP()

		if err != nil {
			log.Println("Error accepting client: ", err)
			continue
		}

		go handle(client_conn)
	}
}

func handle(client *net.TCPConn) {
	
}