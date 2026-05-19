// Command gmail-mcp-local serves a local HTTP MCP endpoint that mirrors
// the tool surface of Google's remote Gmail MCP
// (https://gmailmcp.googleapis.com/mcp/v1) but talks to the standard
// Gmail API at gmail.googleapis.com using a bearer token supplied per
// request via the Authorization header.
//
// This exists as a drop-in for dev/test work while the Google-hosted
// remote endpoint is gated on the Google Workspace Developer Preview
// Program.
//
// Run:
//
//	go run . -addr 127.0.0.1:8080
//
// Then point any MCP client at http://127.0.0.1:8080/mcp with
// `Authorization: Bearer <gmail oauth access token>`.
package main

import (
	"context"
	"flag"
	"log"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"
)

func main() {
	addr := flag.String("addr", "127.0.0.1:8080", "listen address")
	mcpPath := flag.String("path", "/mcp", "MCP endpoint path")
	flag.Parse()

	mux := http.NewServeMux()
	mux.Handle(*mcpPath, withBearer(newMCPHandler()))
	mux.HandleFunc("/healthz", func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusOK)
	})

	srv := &http.Server{
		Addr:              *addr,
		Handler:           mux,
		ReadHeaderTimeout: 10 * time.Second,
	}

	go func() {
		log.Printf("gmail-mcp-local: listening on http://%s%s", *addr, *mcpPath)
		if err := srv.ListenAndServe(); err != nil && err != http.ErrServerClosed {
			log.Fatalf("listen: %v", err)
		}
	}()

	sigCh := make(chan os.Signal, 1)
	signal.Notify(sigCh, syscall.SIGINT, syscall.SIGTERM)
	<-sigCh
	log.Println("gmail-mcp-local: shutting down")
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	_ = srv.Shutdown(ctx)
}
