# ForgeProxy

A TCP proxy and load balancer written in Go using only the standard library.

## v0.1 — Single-Backend TCP Relay

`v0.1` listens on a configured TCP address and relays each client connection bidirectionally to a single TCP Backend. (currently more backends are planned to be added later on with health checking and load balancing)

- Propagates TCP half-close (`CloseWrite` / `SHUT_WR`) independently in each direction before closing both sockets by initating the TCP teardown protocol of FIN ->, <- ACK <- FIN
- defer conn.Close() calls ensure that all file descriptors are freed when goroutines return or exit.
- if a client fails to conenct to a backend the client is dropped and we proceed with looking for the next client and dialing that to the backend

### Build & Run

```bash
go build -o forgeproxy ./cmd/forgeproxy
./forgeproxy -listen 127.0.0.1:8080 -backend 127.0.0.1:9000
```

### Test & Verify

```bash
go vet ./... 
go test -race -count=1 -v ./...
go-mutesting --quiet ./internal/proxy/...
```

### Key Design Decisions

- **Standard library only:** no external dependencies and no `net/http` in `internal/proxy`.
- **`Listen` vs. `Serve(ln, backendAddr)` split:** binding the `TCPListener` synchronously before calling `Serve` lets tests bind `127.0.0.1:0` and guarantees the accept queue exists before any client dials (no `time.Sleep`).
- **Independent half-close via `CloseWrite()`:** when one copy direction reads `io.EOF`, it calls `dst.CloseWrite()` rather than `Close()`, allowing the reverse direction to finish delivering data before `handleConnection` returns and runs `defer Close()` on both sockets.
- **Process `n > 0` before checking `io.EOF`:** `io.Reader.Read` may return final bytes alongside `io.EOF` in the same call; writing `buf[:n]` first prevents silent truncation.

### Verification Evidence

The current version is completely data race safe on all tested runs

- **Automated suite (`internal/proxy/proxy_test.go`, clean under `-race`):**
  - 1 B, 64 KiB, and 8 MiB echo round-trips (concurrent writer goroutine to avoid TCP buffer deadlock).
  - Dead-backend client close (`io.EOF`) followed by next-client recovery.
  - Half-close `drain-then-reply` and `send-then-close` backends asserting exact byte counts and `io.EOF`.
  - 200 concurrent echo clients (byte-exact) with goroutine count returning to baseline within 2 s.
  - 1 MiB silent-close client verifying zero leaked backend connections and goroutine recovery within 2 s.
- **Manual cross-namespace run (`ns1` `10.0.0.1/24` → `veth` → `ns2` `10.0.0.2/24`, 65,536 B echoed byte-exact with counts printed on both ends):** [docs/runs/v0.1-namespace-run.txt](docs/runs/v0.1-namespace-run.txt).
- **Mutation check (`go-mutesting` on `./internal/proxy/...`):** 24 killed / 31 escaped (42.86%; remaining escapes are primarily harmless CLI logging removals and can be ignored 
- 
### Debugging Note (v0.1)

1. **Half-close vs. unread-data `RST`:** In `v0.1 C2`, Although I was expecting FIN to be sent on a closing socket to the other end host but this section of work made me realize that when data is present on a socket uncollected or unread by the userspace application read buffer and that is closed it returns a RST to show that the bytes weren't read.
2. **Mutation testing catching a goroutine-leak blind spot (`wg.Add(3)`):** Test bugs caught by mutation checking were mostly harmless log.Printf() removal escapes that didn't really prove the tests were wrong so all test are fine in that regard only thing that was a problem was the test after TestEcho200 test I did not anticicpate that the copyroutimes themselves could still be winding down and only accounted for the 200 goroutines that were in the previos test the 200 Echo clients.
