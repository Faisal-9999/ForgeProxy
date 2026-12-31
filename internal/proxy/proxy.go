package proxy

import (
	"errors"
	"forgeproxy/internal/backend"
	"io"
	"log"
	"net"
	"sync"
)

const copyBufferSize = 32 * 1024

var backendPoolMutex sync.Mutex
var scheduleIndex int = 0

func Listen(listenAddr string, backendAddr []string) error {
	backendPool := backend.InitBackendPool(backendAddr)

	localAddr, err := net.ResolveTCPAddr("tcp", listenAddr)
	if err != nil {
		return err
	}

	ln, err := net.ListenTCP("tcp", localAddr)

	if err != nil {
		return err
	}

	defer ln.Close()

	return Serve(ln, backendPool)
}

func Serve(ln *net.TCPListener, pool []backend.Backend) error {
	for {
		clientConn, err := ln.AcceptTCP()
		if err != nil {
			if errors.Is(err, net.ErrClosed) {
				return nil
			}
			log.Println("accept error:", err)
			continue
		}

		backendAddr := schedule(pool, &backendPoolMutex, &scheduleIndex)

		if backendAddr == nil {
			log.Println("No healthy backends found in the pool")
			clientConn.Close()
			continue
		}

		go handleConnection(clientConn, *backendAddr)
	}
}

func handleConnection(clientConn *net.TCPConn, backendAddr string) {
	defer clientConn.Close()

	remoteAddr, err := net.ResolveTCPAddr("tcp", backendAddr)
	if err != nil {
		log.Println("resolve backend error:", err)
		return
	}

	backendConn, err := net.DialTCP("tcp", nil, remoteAddr)
	if err != nil {
		log.Println("dial backend error:", err)
		return
	}
	defer backendConn.Close()

	var wg sync.WaitGroup
	wg.Add(2)

	go copyRoutine(clientConn, backendConn, &wg)
	go copyRoutine(backendConn, clientConn, &wg)

	wg.Wait()
}

func copyRoutine(src, dst *net.TCPConn, wg *sync.WaitGroup) {
	defer wg.Done()

	buf := make([]byte, copyBufferSize)
	for {
		n, srcErr := src.Read(buf)
		if n > 0 {
			if _, dstErr := dst.Write(buf[:n]); dstErr != nil {
				log.Println("write error:", dstErr)
				_ = src.Close()
				_ = dst.Close()
				return
			}
		}

		if srcErr == io.EOF {
			_ = dst.CloseWrite()
			return
		}

		if srcErr != nil {
			if !errors.Is(srcErr, net.ErrClosed) {
				log.Println("read error:", srcErr)
			}
			_ = src.Close()
			_ = dst.Close()
			return
		}
	}
}
