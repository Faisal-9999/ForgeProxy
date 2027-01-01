package proxy

import (
	"errors"
	"forgeproxy/internal/backend"
	"io"
	"log"
	"net"
	"sync"
	"time"
)

const copyBufferSize = 32 * 1024

type Pool struct {
	BackendPoolMutex *sync.Mutex
	ScheduleIndex    int
	Backends         []backend.Backend
}

//This just sets up everything
//the pool
//the listner conn
//the addres resolution
func Listen(listenAddr string, backendAddr []string, dialTimeout *time.Duration) error {
	backendPool := backend.InitBackendPool(backendAddr, len(backendAddr))

	var backendMut sync.Mutex
	
	pool := &Pool{
		BackendPoolMutex: &backendMut,
		ScheduleIndex:    0,
		Backends:         backendPool,
	}

	localAddr, err := net.ResolveTCPAddr("tcp", listenAddr)
	if err != nil {
		return err
	}

	ln, err := net.ListenTCP("tcp", localAddr)

	if err != nil {
		return err
	}

	defer ln.Close()

	return Serve(ln, pool, *dialTimeout)
}

func Serve(ln *net.TCPListener, pool *Pool, dialTimeout time.Duration) error {
	for {
		clientConn, err := ln.AcceptTCP()
		if err != nil {
			if errors.Is(err, net.ErrClosed) {
				return nil
			}
			log.Println("accept error:", err)
			continue
		}

		backendAddr := schedule(pool.Backends, pool.BackendPoolMutex, &pool.ScheduleIndex)

		if backendAddr == nil {
			log.Println("No healthy backends found in the pool")
			clientConn.Close()
			continue
		}

		go handleConnection(clientConn, *backendAddr, dialTimeout)
	}
}

func handleConnection(clientConn *net.TCPConn, backendAddr string, dialTimeout time.Duration) {
	defer clientConn.Close()

	dialer := net.Dialer{
		Timeout:   dialTimeout,
		LocalAddr: nil,
	}

	backendConn, err := dialer.Dial("tcp", backendAddr)

	if err != nil {
		log.Println("dial backend error:", err)
		return
	}

	defer backendConn.Close()

	backendTCPConn, ok := backendConn.(*net.TCPConn)

	if !ok {
		log.Println("Client is a non-TCP connection: ", err)
		return
	}

	var wg sync.WaitGroup
	wg.Add(2)

	go copyRoutine(clientConn, backendTCPConn, &wg)
	go copyRoutine(backendTCPConn, clientConn, &wg)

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

