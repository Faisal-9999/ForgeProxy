package main

import (
	"flag"
	"fmt"
	"forgeproxy/internal/proxy"
	"log"
	"os"
	"strings"
	"time"
)

func main() {
	listenAddr := flag.String("listen", ":8080", "address to listen on (e.g. :8080 or 127.0.0.1:8080)")
	backendsFlag := flag.String("backends", "", "comma-separated backend TCP addresses (e.g. 127.0.0.1:9001,127.0.0.1:9002)")
	dialTimeout := flag.Duration("dial-timeout", 2*time.Second, "timeout for dialing a backend (e.g. 2s, 500ms)")
	flag.Parse()

	backends, err := parseBackends(*backendsFlag)
	if flag.NArg() > 0 || *listenAddr == "" || *dialTimeout <= 0 || err != nil {
		if err != nil {
			fmt.Fprintln(os.Stderr, "error:", err)
		} else if *dialTimeout <= 0 {
			fmt.Fprintln(os.Stderr, "error: -dial-timeout must be greater than 0")
		}
		fmt.Fprintln(os.Stderr, "usage: forgeproxy -listen <addr> -backends <addr1,addr2,...> [-dial-timeout <duration>]")
		flag.PrintDefaults()
		os.Exit(2)
	}

	if err := proxy.Listen(*listenAddr, backends, dialTimeout); err != nil {
		log.Fatal(err)
	}
}

func parseBackends(raw string) ([]string, error) {
	if strings.TrimSpace(raw) == "" {
		return nil, fmt.Errorf("at least one backend address is required")
	}
	parts := strings.Split(raw, ",")
	backends := make([]string, 0, len(parts))
	for _, p := range parts {
		addr := strings.TrimSpace(p)
		if addr == "" {
			return nil, fmt.Errorf("empty backend address in -backends list")
		}
		backends = append(backends, addr)
	}
	return backends, nil
}
