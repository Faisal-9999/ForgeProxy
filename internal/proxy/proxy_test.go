package proxy_test

import (
	"bytes"
	"errors"
	"fmt"
	"forgeproxy/internal/backend"
	"forgeproxy/internal/proxy"
	"io"
	"net"
	"runtime"
	"strconv"
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

func startBackend(t *testing.T, addr string, serve func(*net.TCPListener) error) string {
	t.Helper()

	tcpAddr, err := net.ResolveTCPAddr("tcp", addr)
	if err != nil {
		t.Fatalf("resolve backend addr %q: %v", addr, err)
	}

	ln, err := net.ListenTCP("tcp", tcpAddr)
	if err != nil {
		t.Fatalf("listen backend %q: %v", addr, err)
	}

	done := make(chan struct{})
	go func() {
		defer close(done)
		_ = serve(ln)
	}()

	t.Cleanup(func() {
		_ = ln.Close()
		<-done
	})

	return ln.Addr().String()
}

func startEchoBackend(t *testing.T, addr string) string {
	t.Helper()
	return startBackend(t, addr, backend.ServeEcho)
}

func startProxy(t *testing.T, backendAddr string) string {
	t.Helper()
	return startProxyPool(t, []string{backendAddr})
}

func startProxyPool(t *testing.T, backendAddrs []string) string {
	t.Helper()
	return startProxyPoolWithTimeout(t, backendAddrs, 2*time.Second)
}

func startProxyPoolWithTimeout(t *testing.T, backendAddrs []string, dialTimeout time.Duration) string {
	t.Helper()

	tcpAddr, err := net.ResolveTCPAddr("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatalf("resolve proxy addr: %v", err)
	}

	ln, err := net.ListenTCP("tcp", tcpAddr)
	if err != nil {
		t.Fatalf("listen proxy: %v", err)
	}

	pool := &proxy.Pool{
		BackendPoolMutex: &sync.Mutex{},
		ScheduleIndex:    0,
		Backends:         backend.InitBackendPool(backendAddrs, len(backendAddrs)),
	}

	done := make(chan struct{})
	go func() {
		defer close(done)
		_ = proxy.Serve(ln, pool, dialTimeout)
	}()

	t.Cleanup(func() {
		_ = ln.Close()
		<-done
	})

	return ln.Addr().String()
}

func makePayload(size int) []byte {
	buf := make([]byte, size)
	for i := range buf {
		buf[i] = byte((i*31 + 7) & 0xff)
	}
	return buf
}

func assertEchoRoundTrip(t *testing.T, proxyAddr string, payload []byte) {
	t.Helper()

	conn, err := net.Dial("tcp", proxyAddr)
	if err != nil {
		t.Fatalf("dial proxy %s: %v", proxyAddr, err)
	}
	tcpConn, ok := conn.(*net.TCPConn)
	if !ok {
		_ = conn.Close()
		t.Fatalf("expected *net.TCPConn, got %T", conn)
	}
	defer tcpConn.Close()

	if err := tcpConn.SetDeadline(time.Now().Add(15 * time.Second)); err != nil {
		t.Fatalf("set deadline: %v", err)
	}

	// Write in a separate goroutine so large payloads (e.g. 8 MiB) do not
	// deadlock when TCP send/receive buffers fill before the client reads.
	writeErrCh := make(chan error, 1)
	go func() {
		if _, wErr := tcpConn.Write(payload); wErr != nil {
			writeErrCh <- wErr
			return
		}
		writeErrCh <- tcpConn.CloseWrite()
	}()

	got, readErr := io.ReadAll(tcpConn)
	if readErr != nil {
		t.Fatalf("read echoed payload (%d B): %v", len(payload), readErr)
	}
	if wErr := <-writeErrCh; wErr != nil {
		t.Fatalf("write/CloseWrite payload (%d B): %v", len(payload), wErr)
	}

	if len(got) != len(payload) {
		t.Fatalf("byte count mismatch: got %d, want %d", len(got), len(payload))
	}
	if !bytes.Equal(got, payload) {
		t.Fatalf("echoed payload content mismatch for %d B", len(payload))
	}
}

func TestEchoRoundTrip(t *testing.T) {
	backendAddr := startEchoBackend(t, "127.0.0.1:0")
	proxyAddr := startProxy(t, backendAddr)

	cases := []struct {
		name string
		size int
	}{
		{name: "1B", size: 1},
		{name: "64KiB", size: 64 * 1024},
		{name: "8MiB", size: 8 * 1024 * 1024},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			assertEchoRoundTrip(t, proxyAddr, makePayload(tc.size))
		})
	}
}

func TestDeadBackendClosesClientAndServesNext(t *testing.T) {
	// Reserve an ephemeral address, then immediately close it so nothing listens.
	tmpLn, err := net.ListenTCP("tcp", &net.TCPAddr{IP: net.IPv4(127, 0, 0, 1), Port: 0})
	if err != nil {
		t.Fatalf("reserve dead backend addr: %v", err)
	}
	backendAddr := tmpLn.Addr().String()
	if err := tmpLn.Close(); err != nil {
		t.Fatalf("close temp listener: %v", err)
	}

	proxyAddr := startProxy(t, backendAddr)

	// Client 1 connects while nothing listens on backendAddr: proxy must close it.
	c1, err := net.Dial("tcp", proxyAddr)
	if err != nil {
		t.Fatalf("dial proxy for dead-backend test: %v", err)
	}
	defer c1.Close()

	if err := c1.SetReadDeadline(time.Now().Add(3 * time.Second)); err != nil {
		t.Fatalf("set read deadline: %v", err)
	}

	var buf [16]byte
	n, err := c1.Read(buf[:])
	if n != 0 || !errors.Is(err, io.EOF) {
		t.Fatalf("expected clean close (0, io.EOF) on dead backend, got (%d, %v)", n, err)
	}

	startEchoBackend(t, backendAddr)
	assertEchoRoundTrip(t, proxyAddr, makePayload(4096))
}

func TestDrainThenReply(t *testing.T) {
	addr := "127.0.0.1:0"

	backendAddr := startBackend(t, addr, backend.ServeDrainThenReply)
	proxyAddr := startProxy(t, backendAddr)

	resolvedProxyAddr, err := net.ResolveTCPAddr("tcp", proxyAddr)

	if err != nil {
		t.Fatal("Proxy Address Resolution Failed: ", err)
	}

	resolvedLocalAddr, err := net.ResolveTCPAddr("tcp", addr)

	if err != nil {
		t.Fatal("Local Address Resolution Failed: ", err)
	}
	
	clientConn, err := net.DialTCP("tcp", resolvedLocalAddr, resolvedProxyAddr)

	if err != nil {
		t.Fatal("Dial failed: ", err)
	}

	defer clientConn.Close()

	clientConn.SetWriteDeadline(time.Now().Add(time.Second * 15))
	
	if _, err := clientConn.Write([]byte("Message")); err != nil {
		t.Fatal("Error Writing to backend: ", err)
	}

	if err := clientConn.CloseWrite(); err != nil {
		t.Fatal("CloseWrite Failed: ", err)
	}

	bytesRead := 0
	buffer := make([]byte, 10)

	clientConn.SetReadDeadline(time.Now().Add(time.Second * 15))
	
	for {
		n, err := clientConn.Read(buffer[bytesRead:])
		
		bytesRead += n
		
		if err != nil {
			if !errors.Is(err, io.EOF) {
				t.Error("Non-io.EOF Error: ", err)
				break
			}
			
			break
		}
	}

	if bytesRead != 2 {
		t.Error("Lost bytes")
	}

	if !bytes.Equal([]byte("OK"), buffer[:bytesRead]) {
		t.Error("Bytes Mismatch")
	}
}

func TestSendThenClose(t *testing.T) {
	addr := "127.0.0.1:0"

	backendAddr := startBackend(t, addr, backend.ServeSendThenClose)
	proxyAddr := startProxy(t, backendAddr)

	resolvedProxyAddr, err := net.ResolveTCPAddr("tcp", proxyAddr)

	if err != nil {
		t.Fatal("Proxy Address Resolution Failed: ", err)
	}

	resolvedLocalAddr, err := net.ResolveTCPAddr("tcp", addr)

	if err != nil {
		t.Fatal("Local Address Resolution Failed: ", err)
	}
	
	clientConn, err := net.DialTCP("tcp", resolvedLocalAddr, resolvedProxyAddr)

	if err != nil {
		t.Fatal("Dial failed: ", err)
	}

	defer clientConn.Close()

	bytesRead := 0
	buffer := make([]byte, 10)

	clientConn.SetReadDeadline(time.Now().Add(time.Second * 15))
	
	for {
		n, err := clientConn.Read(buffer[bytesRead:])
		
		bytesRead += n
		
		if err != nil {
			if !errors.Is(err, io.EOF) {
				t.Error("Non-io.EOF Error: ", err)
				break
			}
			
			break
		}
	}

	if bytesRead != 2 {
		t.Error("Lost bytes")
	}

	if !bytes.Equal([]byte("OK"), buffer[:bytesRead]) {
		t.Error("Bytes Mismatch")
	}
}

func TestEcho200(t *testing.T) {
	addr := "127.0.0.1:0"

	backendAddr := startBackend(t, addr, backend.ServeEcho)
	proxyAddr := startProxy(t, backendAddr)

	//This is to make sure ServeEcho goroutine is active as well
	//baseline of 5 goroutines backend, proxy, ServeEcho, the go test routine as well, as TestEcho200 routine
	assertEchoRoundTrip(t, proxyAddr, []byte("warmup"))

	baseline := runtime.NumGoroutine()

	var wg sync.WaitGroup
	errChan := make(chan error, 200)

	for i := range(200) {
		
		wg.Add(1)
		
		go func(wg *sync.WaitGroup, errChan chan error, id int) {
			defer wg.Done()
			
			proxAddr, err := net.ResolveTCPAddr("tcp", proxyAddr)

			if err != nil {
				errChan <- err
				return
			}
			localAddr, err := net.ResolveTCPAddr("tcp", addr)

			if err != nil {
				errChan <- err
				return
			}
			
			fd, err := net.DialTCP("tcp", localAddr, proxAddr)

			if err != nil {
				errChan <- err
				return
			}

			defer fd.Close()

			message := fmt.Sprintf("SENDING MESSAGE %d", i)

			if err := fd.SetWriteDeadline(time.Now().Add(time.Second * 5)); err != nil {
				errChan <- err
				return
			}
			
			if _, err := fd.Write([]byte(message)); err != nil {
				errChan <- err
				return
			}

			fd.CloseWrite()

			if err := fd.SetReadDeadline(time.Now().Add(time.Second * 5)); err != nil {
				errChan <- err
				return
			}
			
			bytesRead, err := io.ReadAll(fd)

			if err != nil {
				errChan <- err
				return
			}

			if !bytes.Equal(bytesRead, []byte(message)) {
				unequalByteError := errors.New("Bytes mismatch in length or content")
				errChan <- unequalByteError
			}
		}(&wg, errChan, i)
	}

	wg.Wait()

	if len(errChan) != 0 {
		t.Errorf("Error Occurred During 200 Echo")
	}

	deadline := time.Now().Add(2 * time.Second)
	var after int
	for {
		after = runtime.NumGoroutine()
		if after <= baseline || time.Now().After(deadline) {
			break
		}
		time.Sleep(10 * time.Millisecond)
	}

	t.Logf("TestEcho200 goroutines before=%d after=%d", baseline, after)

	if after > baseline {
		t.Errorf("leaked goroutines after 200 echo: before=%d after=%d", baseline, after)
	}
}

func serveCountingEcho(ln *net.TCPListener, active *atomic.Int64) error {
	for {
		conn, err := ln.AcceptTCP()
		if err != nil {
			if errors.Is(err, net.ErrClosed) {
				return nil
			}
			return err
		}
		active.Add(1)
		go func(c *net.TCPConn) {
			defer active.Add(-1)
			defer c.Close()
			buf := make([]byte, 32*1024)
			for {
				n, readErr := c.Read(buf)
				if n > 0 {
					if _, writeErr := c.Write(buf[:n]); writeErr != nil {
						return
					}
				}
				if readErr != nil {
					return
				}
			}
		}(conn)
	}
}

func TestOneMBSilenceClose(t *testing.T) {
	addr := "127.0.0.1:0"

	var activeBackend atomic.Int64
	backendAddr := startBackend(t, addr, func(ln *net.TCPListener) error {
		return serveCountingEcho(ln, &activeBackend)
	})
	proxyAddr := startProxy(t, backendAddr)

	baseline := runtime.NumGoroutine()

	resolvedProxyAddr, err := net.ResolveTCPAddr("tcp", proxyAddr)
	if err != nil {
		t.Fatalf("resolve proxy addr: %v", err)
	}

	fd, err := net.DialTCP("tcp", nil, resolvedProxyAddr)
	if err != nil {
		t.Fatalf("dial proxy: %v", err)
	}

	if err := fd.SetWriteDeadline(time.Now().Add(5 * time.Second)); err != nil {
		_ = fd.Close()
		t.Fatalf("set write deadline: %v", err)
	}

	buf := makePayload(1 << 20)
	if _, err := fd.Write(buf); err != nil {
		_ = fd.Close()
		t.Fatalf("write 1 MiB payload: %v", err)
	}

	if err := fd.Close(); err != nil {
		t.Fatalf("close client conn: %v", err)
	}

	deadline := time.Now().Add(2 * time.Second)
	var after int
	var openBackends int64
	for {
		after = runtime.NumGoroutine()
		openBackends = activeBackend.Load()
		if openBackends == 0 && after <= baseline {
			break
		}
		if time.Now().After(deadline) {
			break
		}
		time.Sleep(10 * time.Millisecond)
	}

	t.Logf("goroutines before=%d after=%d activeBackend=%d", baseline, after, openBackends)

	if openBackends != 0 {
		t.Errorf("leaked backend connections: got %d, want 0", openBackends)
	}
	if after > baseline {
		t.Errorf("leaked goroutines: before=%d after=%d (did not recover within 2s)", baseline, after)
	}
}

func Test300ClientsBackendID(t *testing.T) {

	var pool []string

	for i := range(3) {
		resolvedAddr, err := net.ResolveTCPAddr("tcp", "127.0.0.1:0")

		if err != nil {
			t.Fatal("Err: ", err)
		}
		
		listener, err := net.ListenTCP("tcp", resolvedAddr)

		if err != nil {
			t.Fatal("Error: ", err)
		}

		pool = append(pool, listener.Addr().String())
		
		go backend.ServeIdentifiable(listener, strconv.Itoa(i + 1))
	}

	proxyAddr := startProxyPool(t, pool)

	numCheck := make(map[string]int)

	for range(300) {
		fd, err := net.Dial("tcp", proxyAddr)

		if err != nil {
			t.Fatal("3 backend connection failed")
		}

		bytes, err := io.ReadAll(fd)

		if err != nil {
			t.Fatal("Byte receive failure from 3 backends")
		}

		numCheck[string(bytes)]++

		fd.Close()
	}

	t.Logf("backend counts: 1=%d 2=%d 3=%d", numCheck["1"], numCheck["2"], numCheck["3"])

	if numCheck["1"] != 100 || numCheck["2"] != 100 || numCheck["3"] != 100 {
		t.Fatalf("Unequal Load balancing")
	}
}

func TestDialTimeout(t *testing.T) {
	const dialTimeout = 300 * time.Millisecond

	proxyAddr := startProxyPoolWithTimeout(t, []string{"192.0.2.1:9999"}, dialTimeout)

	startTime := time.Now()
	clientConn, err := net.Dial("tcp", proxyAddr)
	if err != nil {
		t.Fatalf("dial proxy: %v", err)
	}
	defer clientConn.Close()

	if err := clientConn.SetReadDeadline(time.Now().Add(2 * time.Second)); err != nil {
		t.Fatalf("set read deadline: %v", err)
	}

	var buf [16]byte
	n, err := clientConn.Read(buf[:])
	elapsed := time.Since(startTime)

	t.Logf("dial-timeout failure duration: %v (configured timeout=%v)", elapsed, dialTimeout)

	if n != 0 || !errors.Is(err, io.EOF) {
		t.Fatalf("expected clean close (0, io.EOF) after dial timeout, got (%d, %v)", n, err)
	}
	if elapsed < 250*time.Millisecond {
		t.Fatalf("closed too quickly (%v < 250ms); likely immediate error instead of dial timeout", elapsed)
	}
	if elapsed > 1*time.Second {
		t.Fatalf("dial timeout took too long (%v > 1s) for configured %v", elapsed, dialTimeout)
	}
}