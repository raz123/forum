package agents

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"time"

	"forum/internal/debate"
)

const (
	// defaultTimeout bounds a single agent HTTP call when no client is provided.
	defaultTimeout = 120 * time.Second
	// maxErrBody caps how much of a non-2xx response body is echoed into errors.
	maxErrBody = 512
	// maxRespBody caps how much of a success body is read.
	maxRespBody = 4 << 20
)

// HTTPProvider calls a debate agent endpoint over HTTP. The Auth value, if
// set, is sent as "Authorization: Bearer <Auth>" and is never logged.
type HTTPProvider struct {
	URL    string
	Auth   string
	Client *http.Client
}

var (
	_ Agent       = (*HTTPProvider)(nil)
	_ BallotAgent = (*HTTPProvider)(nil)
)

func (p *HTTPProvider) client() *http.Client {
	if p.Client != nil {
		return p.Client
	}
	return &http.Client{Timeout: defaultTimeout}
}

// post JSON-encodes payload, POSTs it to p.URL, and returns the raw response
// body. Non-2xx responses become errors carrying the status and a truncated
// body (≤512 bytes).
func (p *HTTPProvider) post(ctx context.Context, payload any) ([]byte, error) {
	body, err := json.Marshal(payload)
	if err != nil {
		return nil, fmt.Errorf("agents: encode request: %w", err)
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, p.URL, bytes.NewReader(body))
	if err != nil {
		return nil, fmt.Errorf("agents: build request: %w", err)
	}
	req.Header.Set("Content-Type", "application/json")
	if p.Auth != "" {
		req.Header.Set("Authorization", "Bearer "+p.Auth)
	}
	resp, err := p.client().Do(req)
	if err != nil {
		return nil, fmt.Errorf("agents: request to %s failed: %w", p.URL, err)
	}
	defer resp.Body.Close()
	raw, err := io.ReadAll(io.LimitReader(resp.Body, maxRespBody))
	if err != nil {
		return nil, fmt.Errorf("agents: read response from %s: %w", p.URL, err)
	}
	if resp.StatusCode < 200 || resp.StatusCode > 299 {
		return nil, fmt.Errorf("agents: %s returned status %d: %s", p.URL, resp.StatusCode, truncateBody(raw, maxErrBody))
	}
	return raw, nil
}

// Submit posts the packet and decodes the response into a SubmissionResult.
// The response may be a direct submission object or a wrapper
// {"model": "...", "submission": {...}}; the inner object is decoded with
// unknown fields rejected so endpoint typos surface early.
func (p *HTTPProvider) Submit(ctx context.Context, packet debate.Packet) (SubmissionResult, error) {
	raw, err := p.post(ctx, packet)
	if err != nil {
		return SubmissionResult{}, err
	}
	inner, model, err := unwrap(raw, "submission")
	if err != nil {
		return SubmissionResult{}, err
	}
	var sub debate.Submission
	if err := decodeStrict(inner, &sub); err != nil {
		return SubmissionResult{}, fmt.Errorf("agents: decode submission from %s: %w", p.URL, err)
	}
	return SubmissionResult{Submission: sub, Model: model}, nil
}

// Ballot posts the packet and decodes the response into a BallotResult. The
// response may be a direct ballot object or a wrapper
// {"model": "...", "ballot": {...}}.
func (p *HTTPProvider) Ballot(ctx context.Context, packet debate.BallotPacket) (BallotResult, error) {
	raw, err := p.post(ctx, packet)
	if err != nil {
		return BallotResult{}, err
	}
	inner, model, err := unwrap(raw, "ballot")
	if err != nil {
		return BallotResult{}, err
	}
	var ballot debate.Ballot
	if err := decodeStrict(inner, &ballot); err != nil {
		return BallotResult{}, fmt.Errorf("agents: decode ballot from %s: %w", p.URL, err)
	}
	return BallotResult{Ballot: ballot, Model: model}, nil
}

// unwrap inspects a raw response object: if it carries the wrapper key, it
// returns the wrapped value plus the "model" field (empty when absent);
// otherwise it returns the raw object unchanged (direct shape).
func unwrap(raw []byte, key string) (inner []byte, model string, err error) {
	var probe map[string]json.RawMessage
	if err := json.Unmarshal(raw, &probe); err != nil {
		return nil, "", fmt.Errorf("agents: decode response: %w", err)
	}
	wrapped, isWrapper := probe[key]
	if !isWrapper {
		return raw, "", nil
	}
	if m, ok := probe["model"]; ok && string(m) != "null" {
		if err := json.Unmarshal(m, &model); err != nil {
			return nil, "", fmt.Errorf("agents: decode response model field: %w", err)
		}
	}
	return wrapped, model, nil
}

// decodeStrict decodes a single JSON value into v, rejecting unknown fields
// and trailing data.
func decodeStrict(raw []byte, v any) error {
	dec := json.NewDecoder(bytes.NewReader(raw))
	dec.DisallowUnknownFields()
	if err := dec.Decode(v); err != nil {
		return err
	}
	if err := dec.Decode(&json.RawMessage{}); err != io.EOF {
		return fmt.Errorf("trailing data after JSON value")
	}
	return nil
}

func truncateBody(b []byte, n int) string {
	if len(b) <= n {
		return string(b)
	}
	return string(b[:n]) + "..."
}
