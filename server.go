package main

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"strings"

	"github.com/modelcontextprotocol/go-sdk/mcp"
	gmailapi "google.golang.org/api/gmail/v1"
	"google.golang.org/api/option"
)

type bearerKey struct{}

func withBearer(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		fields := strings.Fields(r.Header.Get("Authorization"))
		if len(fields) != 2 || !strings.EqualFold(fields[0], "Bearer") || fields[1] == "" {
			w.Header().Set("WWW-Authenticate", `Bearer realm="gmail-mcp-local"`)
			http.Error(w, "missing bearer token", http.StatusUnauthorized)
			return
		}
		ctx := context.WithValue(r.Context(), bearerKey{}, fields[1])
		next.ServeHTTP(w, r.WithContext(ctx))
	})
}

func bearerFromContext(ctx context.Context) (string, error) {
	v, ok := ctx.Value(bearerKey{}).(string)
	if !ok || v == "" {
		return "", errors.New("no bearer token in context")
	}
	return v, nil
}

func gmailFromContext(ctx context.Context) (*gmailapi.Service, error) {
	tok, err := bearerFromContext(ctx)
	if err != nil {
		return nil, err
	}
	svc, err := gmailapi.NewService(ctx,
		option.WithoutAuthentication(),
		option.WithHTTPClient(&http.Client{
			Transport: &staticBearerTransport{token: tok, base: http.DefaultTransport},
		}),
	)
	if err != nil {
		return nil, fmt.Errorf("gmail client: %w", err)
	}
	return svc, nil
}

type staticBearerTransport struct {
	token string
	base  http.RoundTripper
}

func (t *staticBearerTransport) RoundTrip(req *http.Request) (*http.Response, error) {
	clone := req.Clone(req.Context())
	clone.Header.Set("Authorization", "Bearer "+t.token)
	return t.base.RoundTrip(clone)
}

func newMCPHandler() http.Handler {
	getServer := func(*http.Request) *mcp.Server {
		srv := mcp.NewServer(
			&mcp.Implementation{Name: "gmail-mcp-local", Version: "0.1.0"},
			&mcp.ServerOptions{},
		)
		registerTools(srv)
		return srv
	}
	return mcp.NewStreamableHTTPHandler(getServer, &mcp.StreamableHTTPOptions{
		Stateless: true,
	})
}

// errResult wraps an error as a non-protocol-error CallToolResult so the
// MCP client surfaces it as a tool-side failure rather than tearing the
// session down. The Gmail API returns rich googleapi.Error values; we
// keep the original error string so callers see status codes & messages.
func errResult(err error) *mcp.CallToolResult {
	return &mcp.CallToolResult{
		IsError: true,
		Content: []mcp.Content{&mcp.TextContent{Text: err.Error()}},
	}
}

// okJSON wraps a Gmail API response into a successful CallToolResult.
// Marshaling is delegated to the caller to keep this allocation-light;
// the wire format is "TextContent containing a JSON blob" which matches
// what Google's hosted Gmail MCP returns for these tools.
func okJSON(text string) *mcp.CallToolResult {
	return &mcp.CallToolResult{
		Content: []mcp.Content{&mcp.TextContent{Text: text}},
	}
}
