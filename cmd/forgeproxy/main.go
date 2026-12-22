package main

import (
	"flag"
	"fmt"
	"forgeproxy/internal/proxy"
	"log"
	"os"
)

func main() {
	listenAddr := flag.String("listen", ":8080", "address to listen on (e.g. :8080 or 127.0.0.1:8080)")
	backendAddr := flag.String("backend", "", "backend TCP address to forward traffic to (e.g. 127.0.0.1:9000)")
	flag.Parse()

	if flag.NArg() > 0 || *listenAddr == "" || *backendAddr == "" {
		fmt.Fprintln(os.Stderr, "usage: forgeproxy -listen <addr> -backend <addr>")
		flag.PrintDefaults()
		os.Exit(2)
	}

	if err := proxy.Listen(*listenAddr, *backendAddr); err != nil {
		log.Fatal(err)
	}
}
