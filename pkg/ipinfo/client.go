// Copyright © 2026 Prabhjot Singh Sethi, All Rights reserved
// Author: Prabhjot Singh Sethi <prabhjot.sethi@gmail.com>

package ipinfo

import (
	"context"
	"encoding/json"
	"net"
	"net/http"
	"time"

	"github.com/go-core-stack/core/errors"
)

const (
	// DefaultEndpoint is the ipinfo.io API endpoint used when none is
	// configured
	DefaultEndpoint = "https://ipinfo.io"

	// DefaultTimeout bounds a single request to the upstream API, so a
	// stalled upstream cannot block the caller indefinitely
	DefaultTimeout = 5 * time.Second
)

type IPInfoClient struct {
	endpoint string
	client   *http.Client
}

// Option configures an IPInfoClient
type Option func(*IPInfoClient)

// WithEndpoint overrides the upstream API endpoint, e.g. to point the
// client to a test server
func WithEndpoint(endpoint string) Option {
	return func(c *IPInfoClient) {
		c.endpoint = endpoint
	}
}

func (c *IPInfoClient) GetIPInfo(ctx context.Context, ip string) (*IPInfoResponse, error) {
	ipEntry := net.ParseIP(ip)

	if ipEntry == nil {
		return nil, errors.Wrapf(errors.InvalidArgument, "invalid IP address: %s", ip)
	}

	if ipEntry.IsPrivate() {
		return nil, errors.Wrapf(errors.InvalidArgument, "private IP address: %s", ip)
	}

	url := c.endpoint + "/" + ip
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("Accept", "application/json")
	resp, err := c.client.Do(req)
	if err != nil {
		return nil, err
	}
	// close the body on every path, including non-200 responses, so
	// the underlying connection is released
	defer func() {
		_ = resp.Body.Close()
	}()
	if resp.StatusCode != http.StatusOK {
		return nil, errors.Wrapf(errors.Unknown, "failed to get IP Info, got response: %s", resp.Status)
	}
	ipInfo := &IPInfoResponse{}
	if err := json.NewDecoder(resp.Body).Decode(ipInfo); err != nil {
		return nil, errors.Wrapf(errors.Unknown, "failed to decode IP Info response: %v", err)
	}
	return ipInfo, nil
}

// NewClient creates an ipinfo client, defaulting to the public
// ipinfo.io endpoint and an http.Client with DefaultTimeout
func NewClient(opts ...Option) *IPInfoClient {
	c := &IPInfoClient{
		endpoint: DefaultEndpoint,
		client:   &http.Client{Timeout: DefaultTimeout},
	}
	for _, opt := range opts {
		opt(c)
	}
	return c
}
