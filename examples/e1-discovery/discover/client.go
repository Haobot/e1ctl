// SPDX-License-Identifier: GPL-3.0-or-later
// Copyright (C) 2026 e1ctl contributors. See LICENSE and THIRD_PARTY_LICENSES.md.

package main

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"strings"
	"time"
)

// Client talks to one e1ctl HTTP API. The token is read from tokenFile on
// every request so rotation does not need a restart.
type Client struct {
	base      string
	tokenFile string
	http      *http.Client
}

func newClient(addr, tokenFile string, timeout time.Duration) *Client {
	return &Client{base: "http://" + addr, tokenFile: tokenFile, http: &http.Client{Timeout: timeout}}
}

func (c *Client) token() (string, error) {
	b, err := os.ReadFile(c.tokenFile)
	if err != nil {
		return "", fmt.Errorf("reading the token from %s: %w", c.tokenFile, err)
	}
	return strings.TrimSpace(string(b)), nil
}

func (c *Client) do(ctx context.Context, method, path string, body []byte) ([]byte, int, error) {
	token, err := c.token()
	if err != nil {
		return nil, 0, err
	}
	var r io.Reader
	if body != nil {
		r = bytes.NewReader(body)
	}
	req, err := http.NewRequestWithContext(ctx, method, c.base+path, r)
	if err != nil {
		return nil, 0, err
	}
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	req.Header.Set("Authorization", "Bearer "+token)
	resp, err := c.http.Do(req)
	if err != nil {
		return nil, 0, err
	}
	defer resp.Body.Close()
	data, _ := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
	return data, resp.StatusCode, nil
}

// Health returns the parsed /healthz body.
func (c *Client) Health(ctx context.Context) (map[string]any, error) {
	data, code, err := c.do(ctx, http.MethodGet, "/healthz", nil)
	if err != nil {
		return nil, err
	}
	if code != http.StatusOK {
		return nil, fmt.Errorf("healthz returned %d: %s", code, strings.TrimSpace(string(data)))
	}
	var m map[string]any
	if err := json.Unmarshal(data, &m); err != nil {
		return nil, err
	}
	return m, nil
}

// Sync posts an optional JSON body to /v1/sync and returns the host's JSON.
func (c *Client) Sync(ctx context.Context, body []byte) ([]byte, error) {
	if body == nil {
		body = []byte("{}")
	}
	data, code, err := c.do(ctx, http.MethodPost, "/v1/sync", body)
	if err != nil {
		return nil, err
	}
	if code != http.StatusAccepted && code != http.StatusOK {
		return nil, fmt.Errorf("sync returned %d: %s", code, strings.TrimSpace(string(data)))
	}
	return data, nil
}

// Job returns the host's /v1/jobs/<id> JSON.
func (c *Client) Job(ctx context.Context, id string) ([]byte, error) {
	data, code, err := c.do(ctx, http.MethodGet, "/v1/jobs/"+url.PathEscape(id), nil)
	if err != nil {
		return nil, err
	}
	if code != http.StatusOK {
		return nil, fmt.Errorf("job returned %d: %s", code, strings.TrimSpace(string(data)))
	}
	return data, nil
}
