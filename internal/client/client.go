package client

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"
)

// Config configures the HTTP client.
type Config struct {
	APIURL     string
	Timeout    time.Duration
	UserAgent  string
	MaxRetries int
}

// Client is a small rate-aware, retrying HTTP client for an API.
type Client struct {
	cfg    Config
	client *http.Client
}

// New returns a Client with sane defaults applied. It performs no network I/O.
func New(cfg Config) *Client {
	if cfg.Timeout <= 0 {
		cfg.Timeout = 30 * time.Second
	}
	if cfg.MaxRetries <= 0 {
		cfg.MaxRetries = 3
	}
	return &Client{cfg: cfg, client: &http.Client{Timeout: cfg.Timeout}}
}

// Do performs one request. Idempotent methods retry on 429/5xx; the JSON
// response is unmarshaled into out when out is non-nil. Body is JSON-encoded
// when non-nil. Returns the HTTP status and the last error.
func (c *Client) Do(method, path string, query map[string]string, body, out any) (int, error) {
	u := c.cfg.APIURL + path
	if parsed, err := url.Parse(u); err == nil {
		q := parsed.Query()
		for k, v := range query {
			q.Set(k, v)
		}
		parsed.RawQuery = q.Encode()
		u = parsed.String()
	}

	var reader io.Reader
	if body != nil {
		b, err := json.Marshal(body)
		if err != nil {
			return 0, err
		}
		reader = bytes.NewReader(b)
	}

	req, err := http.NewRequest(method, u, reader)
	if err != nil {
		return 0, err
	}
	req.Header.Set("Accept", "application/json")
	if c.cfg.UserAgent != "" {
		req.Header.Set("User-Agent", c.cfg.UserAgent)
	}
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}

	idempotent := method == http.MethodGet || method == http.MethodPut ||
		method == http.MethodDelete || method == http.MethodHead

	for attempt := 1; ; attempt++ {
		resp, err := c.client.Do(req)
		if err != nil {
			return 0, fmt.Errorf("network error: %w", err)
		}
		respBody, readErr := io.ReadAll(resp.Body)
		resp.Body.Close()
		if readErr != nil {
			return resp.StatusCode, readErr
		}

		retryable := resp.StatusCode == http.StatusTooManyRequests ||
			(resp.StatusCode >= 500 && resp.StatusCode < 600)
		if retryable && idempotent && attempt < c.cfg.MaxRetries {
			wait(c.respAfter(resp.Header), attempt)
			continue
		}

		if resp.StatusCode < 200 || resp.StatusCode >= 300 {
			return resp.StatusCode, fmt.Errorf("error %d: %s", resp.StatusCode, strings.TrimSpace(string(respBody)))
		}
		if out != nil && len(respBody) > 0 {
			if err := json.Unmarshal(respBody, out); err != nil {
				return resp.StatusCode, fmt.Errorf("decode response: %w", err)
			}
		}
		return resp.StatusCode, nil
	}
}

func (c *Client) respAfter(h http.Header) time.Duration {
	raw := h.Get("Retry-After")
	if raw == "" {
		return 0
	}
	if secs, err := strconv.Atoi(raw); err == nil {
		return time.Duration(secs) * time.Second
	}
	if t, err := http.ParseTime(raw); err == nil {
		return time.Until(t)
	}
	return 0
}

func wait(after time.Duration, attempt int) {
	if after > 0 {
		time.Sleep(after)
		return
	}
	d := time.Duration(attempt) * 250 * time.Millisecond
	if d > 5*time.Second {
		d = 5 * time.Second
	}
	time.Sleep(d)
}
