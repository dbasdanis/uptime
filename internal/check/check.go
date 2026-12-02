// Package check performs a single HTTP check against a site.
package check

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"os"
	"strings"
	"sync"
	"syscall"
	"time"

	"github.com/dbasdanis/uptime/internal/config"
)

const maxBody = 2 << 20 // read at most 2 MiB when looking for a keyword

type Result struct {
	Site      config.Site
	At        time.Time
	OK        bool
	Status    int
	LatencyMS int64
	Error     string
}

var client = &http.Client{}

// Run checks one site. It never returns an error: failures are part of the Result.
func Run(ctx context.Context, site config.Site) Result {
	res := Result{Site: site, At: time.Now().UTC()}

	ctx, cancel := context.WithTimeout(ctx, site.Timeout)
	defer cancel()

	req, err := http.NewRequestWithContext(ctx, http.MethodGet, site.URL, nil)
	if err != nil {
		res.Error = "bad request: " + err.Error()
		return res
	}
	req.Header.Set("User-Agent", "uptime-monitor/1.0 (+https://github.com)")
	req.Header.Set("Cache-Control", "no-cache")

	start := time.Now()
	resp, err := client.Do(req)
	res.LatencyMS = time.Since(start).Milliseconds()
	if err != nil {
		res.Error = describe(err)
		return res
	}
	defer resp.Body.Close()
	res.Status = resp.StatusCode

	if resp.StatusCode != site.ExpectedStatus {
		res.Error = fmt.Sprintf("HTTP %d (expected %d)", resp.StatusCode, site.ExpectedStatus)
		return res
	}
	if site.Keyword != "" {
		body, err := io.ReadAll(io.LimitReader(resp.Body, maxBody))
		if err != nil {
			res.Error = "reading body: " + describe(err)
			return res
		}
		if !strings.Contains(string(body), site.Keyword) {
			res.Error = fmt.Sprintf("keyword %q not found", site.Keyword)
			return res
		}
	}
	res.OK = true
	return res
}

// RunAll checks every site concurrently and returns results in config order.
func RunAll(ctx context.Context, sites []config.Site) []Result {
	results := make([]Result, len(sites))
	var wg sync.WaitGroup
	for i, s := range sites {
		wg.Add(1)
		go func(i int, s config.Site) {
			defer wg.Done()
			results[i] = Run(ctx, s)
		}(i, s)
	}
	wg.Wait()
	return results
}

// describe turns a transport error into a short, human-readable reason.
func describe(err error) string {
	var dnsErr *net.DNSError
	var urlErr *url.Error
	switch {
	case errors.Is(err, context.DeadlineExceeded) || os.IsTimeout(err):
		return "timeout"
	case errors.As(err, &dnsErr):
		return "DNS lookup failed: " + dnsErr.Err
	case errors.Is(err, syscall.ECONNREFUSED):
		return "connection refused"
	case errors.Is(err, syscall.ECONNRESET):
		return "connection reset"
	case errors.As(err, &urlErr):
		return urlErr.Err.Error() // drop the `Get "https://..."` prefix
	}
	return err.Error()
}
