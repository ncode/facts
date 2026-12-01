package engine

import (
	"context"
	"io"
	"net/http"
	"time"
)

// metadataMaxBodyBytes caps every cloud metadata response read. The link-local
// metadata endpoints return small documents; the cap fails closed against a
// hostile or misrouted endpoint streaming an unbounded body.
const metadataMaxBodyBytes = 1 << 20

var metadataTransport = &http.Transport{
	MaxIdleConns:    8,
	IdleConnTimeout: 30 * time.Second,
}

// newMetadataHTTPClient keeps link-local requests on the configured endpoint.
func newMetadataHTTPClient(timeout time.Duration) *http.Client {
	return &http.Client{
		Timeout:   timeout,
		Transport: metadataTransport,
		CheckRedirect: func(*http.Request, []*http.Request) error {
			return http.ErrUseLastResponse
		},
	}
}

// fetchMetadata performs one metadata request and fails closed: any transport
// error, a non-200 status, or a body read error yields ok=false. The body is
// capped at metadataMaxBodyBytes and returned untrimmed (callers trim as their
// contract requires). respHeader is returned so callers can enforce a required
// response header (GCE's Metadata-Flavor echo); it is nil when ok is false.
func fetchMetadata(ctx context.Context, client *http.Client, method, url string, headers map[string]string) (string, http.Header, bool) {
	body, header, status := fetchMetadataStatus(ctx, client, method, url, headers)
	return body, header, status == http.StatusOK
}

// A zero status represents an incomplete exchange, including a body read failure.
func fetchMetadataStatus(ctx context.Context, client *http.Client, method, url string, headers map[string]string) (string, http.Header, int) {
	req, err := http.NewRequestWithContext(ctx, method, url, nil)
	if err != nil {
		return "", nil, 0
	}
	for name, value := range headers {
		req.Header.Set(name, value)
	}
	resp, err := client.Do(req)
	if err != nil {
		return "", nil, 0
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return "", nil, resp.StatusCode
	}
	data, err := io.ReadAll(io.LimitReader(resp.Body, metadataMaxBodyBytes))
	if err != nil {
		return "", nil, 0
	}
	return string(data), resp.Header, resp.StatusCode
}
