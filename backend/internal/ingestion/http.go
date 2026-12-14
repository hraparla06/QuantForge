package ingestion

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"math/rand/v2"
	"net"
	"net/http"
	"net/netip"
	"net/url"
	"strconv"
	"strings"
	"time"

	"github.com/hraparla06/QuantForge/backend/internal/storage"
)

type cachedResponse struct {
	data  []byte
	until time.Time
}

// Client serializes requests and keeps a bounded per-process response cache.
type Client struct {
	http  *http.Client
	hosts map[string]bool
	agent string
	gate  chan struct{}
	pause time.Duration
	next  time.Time
	cache map[string]cachedResponse
}

func NewClient(hosts []string, agent string) (*Client, error) {
	if !strings.Contains(agent, "@") || strings.IndexFunc(agent, func(r rune) bool { return r < 32 || r > 126 }) >= 0 ||
		len(agent) > 200 || len(hosts) == 0 {
		return nil, errors.New("provide a provider User-Agent with a contact email")
	}
	allowed := make(map[string]bool)
	for _, host := range hosts {
		if host == "" || strings.ContainsAny(host, ":/@\\?#[]") || net.ParseIP(host) != nil {
			return nil, errors.New("invalid provider hostname")
		}
		allowed[strings.ToLower(host)] = true
	}
	transport := &http.Transport{
		DialContext:           publicDial,
		TLSHandshakeTimeout:   3 * time.Second,
		ResponseHeaderTimeout: 4 * time.Second,
		MaxIdleConns:          4,
		IdleConnTimeout:       30 * time.Second,
	}
	return &Client{
		http: &http.Client{Transport: transport, Timeout: 8 * time.Second,
			CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }},
		hosts: allowed, agent: agent, gate: make(chan struct{}, 1), pause: 250 * time.Millisecond,
		cache: make(map[string]cachedResponse),
	}, nil
}

func publicDial(ctx context.Context, network, address string) (net.Conn, error) {
	host, port, err := net.SplitHostPort(address)
	if err != nil {
		return nil, err
	}
	ips, err := net.DefaultResolver.LookupNetIP(ctx, "ip", host)
	if err != nil {
		return nil, err
	}
	dialer := net.Dialer{Timeout: 2 * time.Second}
	for _, ip := range ips {
		ip = ip.Unmap()
		if !ip.IsGlobalUnicast() || ip.IsPrivate() || netip.MustParsePrefix("100.64.0.0/10").Contains(ip) ||
			netip.MustParsePrefix("192.0.0.0/24").Contains(ip) {
			continue
		}
		connection, err := dialer.DialContext(ctx, network, net.JoinHostPort(ip.String(), port))
		if err == nil {
			return connection, nil
		}
	}
	return nil, errors.New("no reachable public provider address")
}

func wait(ctx context.Context, duration time.Duration) error {
	timer := time.NewTimer(max(0, duration))
	defer timer.Stop()
	select {
	case <-ctx.Done():
		return ctx.Err()
	case <-timer.C:
		return nil
	}
}

func (c *Client) Get(ctx context.Context, target string) ([]byte, error) {
	link, err := url.Parse(target)
	if err != nil || link.Scheme != "https" || !c.hosts[strings.ToLower(link.Hostname())] ||
		link.User != nil || (link.Port() != "" && link.Port() != "443") || link.Fragment != "" {
		return nil, errors.New("provider URL is not on the HTTPS allowlist")
	}
	ctx, cancel := context.WithTimeout(ctx, 20*time.Second)
	defer cancel()
	select {
	case <-ctx.Done():
		return nil, ctx.Err()
	case c.gate <- struct{}{}:
	}
	defer func() { <-c.gate }()
	if cached, ok := c.cache[target]; ok && time.Now().Before(cached.until) {
		return bytes.Clone(cached.data), nil
	}
	var failure error
	for attempt := 0; attempt < 3; attempt++ {
		if err := wait(ctx, time.Until(c.next)); err != nil {
			return nil, err
		}
		request, err := http.NewRequestWithContext(ctx, http.MethodGet, target, nil)
		if err != nil {
			return nil, err
		}
		request.Header.Set("User-Agent", c.agent)
		c.next = time.Now().Add(c.pause)
		response, err := c.http.Do(request)
		delay := time.Duration(1<<attempt)*200*time.Millisecond + time.Duration(rand.IntN(100))*time.Millisecond
		if err != nil {
			failure = err
		} else if response.StatusCode == http.StatusOK {
			data, err := io.ReadAll(io.LimitReader(response.Body, storage.MaxArtifact+1))
			response.Body.Close()
			if err != nil {
				return nil, err
			}
			if len(data) > storage.MaxArtifact {
				return nil, errors.New("provider response exceeds size limit")
			}
			if len(c.cache) >= 4 {
				clear(c.cache)
			}
			c.cache[target] = cachedResponse{bytes.Clone(data), time.Now().Add(2 * time.Minute)}
			return data, nil
		} else {
			response.Body.Close()
			failure = fmt.Errorf("provider HTTP status %d", response.StatusCode)
			if response.StatusCode != 429 && response.StatusCode < 500 {
				return nil, failure
			}
			if raw := response.Header.Get("Retry-After"); raw != "" {
				var requested time.Duration
				if seconds, err := strconv.ParseInt(raw, 10, 32); err == nil && seconds >= 0 {
					requested = time.Duration(seconds) * time.Second
				} else if date, err := http.ParseTime(raw); err == nil {
					requested = time.Until(date)
				}
				delay = max(delay, requested)
				promised := time.Now().Add(delay)
				if promised.After(c.next) {
					c.next = promised
				}
				if requested > 5*time.Second {
					return nil, failure
				}
			}
		}
		if attempt < 2 {
			if err := wait(ctx, delay); err != nil {
				return nil, err
			}
		}
	}
	return nil, failure
}
