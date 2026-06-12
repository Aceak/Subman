package daemon

import (
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"time"

	"github.com/neo/subman/internal/config"
	"github.com/neo/subman/internal/logger"
)

var defaultHTTPClient = &http.Client{
	Timeout: 30 * time.Second,
}

// updateOne downloads a single subscription and updates its runtime state.
// If force is true, skips ETag conditional request.
func updateOne(cfg *config.Config, sub *config.Subscription, log *logger.Logger, force bool) string {
	startTime := time.Now()

	// Build request
	req, err := http.NewRequest("GET", sub.URL, nil)
	if err != nil {
		return failUpdate(sub, fmt.Sprintf("build request: %v", err), log)
	}

	// Set User-Agent
	req.Header.Set("User-Agent", cfg.ResolveAgent(sub))

	// Set custom headers
	for k, v := range sub.Headers {
		req.Header.Set(k, v)
	}

	// ETag conditional request (skip if force)
	if sub.ETag != "" && !force {
		req.Header.Set("If-None-Match", sub.ETag)
	}

	// Get HTTP client (with proxy if configured)
	client := getClient(sub)

	// Execute request
	resp, err := client.Do(req)
	if err != nil {
		return failUpdate(sub, fmt.Sprintf("request: %v", err), log)
	}
	defer resp.Body.Close()

	// 304 Not Modified — content unchanged
	if resp.StatusCode == 304 {
		now := time.Now()
		sub.LastUpdate = now.Format(time.RFC3339)
		sub.LastStatus = "success"
		sub.LastError = ""
		if sub.AutoUpdate != nil && *sub.AutoUpdate {
			interval := cfg.ResolveInterval(sub)
			if d, err := parseDuration(interval); err == nil {
				sub.NextUpdate = now.Add(d).Format(time.RFC3339)
			}
		}
		log.Info("%s: unchanged (304)", sub.Name)
		return "ok: unchanged (304)"
	}

	// Check status code
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return failUpdate(sub, fmt.Sprintf("HTTP %d", resp.StatusCode), log)
	}

	// Read body (with size limit 50MB)
	body, err := io.ReadAll(io.LimitReader(resp.Body, 50*1024*1024))
	if err != nil {
		return failUpdate(sub, fmt.Sprintf("read body: %v", err), log)
	}

	// Check non-empty
	if len(body) == 0 {
		return failUpdate(sub, "empty response", log)
	}

	// Write to output file (atomic: temp then rename)
	outPath := cfg.OutputPath(sub)
	dir := filepath.Dir(outPath)
	if err := os.MkdirAll(dir, 0755); err != nil {
		return failUpdate(sub, fmt.Sprintf("mkdir: %v", err), log)
	}

	tmpPath := outPath + ".tmp"
	if err := os.WriteFile(tmpPath, body, 0644); err != nil {
		return failUpdate(sub, fmt.Sprintf("write: %v", err), log)
	}

	if err := os.Rename(tmpPath, outPath); err != nil {
		os.Remove(tmpPath)
		return failUpdate(sub, fmt.Sprintf("rename: %v", err), log)
	}

	// Update runtime state
	now := time.Now()
	sub.LastUpdate = now.Format(time.RFC3339)
	sub.LastStatus = "success"
	sub.LastError = ""
	sub.LastSize = int64(len(body))

	// Calculate next update (only if auto_update is enabled)
	if sub.AutoUpdate != nil && *sub.AutoUpdate {
		interval := cfg.ResolveInterval(sub)
		if d, err := parseDuration(interval); err == nil {
			sub.NextUpdate = now.Add(d).Format(time.RFC3339)
		}
	} else {
		sub.NextUpdate = ""
	}

	// Save ETag for future conditional requests
	if etag := resp.Header.Get("ETag"); etag != "" {
		sub.ETag = etag
	}

	duration := time.Since(startTime)
	log.Info("%s: downloaded %d bytes in %v", sub.Name, len(body), duration.Round(time.Millisecond))

	return fmt.Sprintf("ok: %d bytes", len(body))
}

func failUpdate(sub *config.Subscription, errMsg string, log *logger.Logger) string {
	now := time.Now()
	sub.LastUpdate = now.Format(time.RFC3339)
	sub.LastStatus = "failed"
	sub.LastError = errMsg
	// Retry after 1h on failure (only if auto_update is enabled)
	if sub.AutoUpdate != nil && *sub.AutoUpdate {
		sub.NextUpdate = now.Add(1 * time.Hour).Format(time.RFC3339)
	}

	log.Error("%s: %s", sub.Name, errMsg)
	return fmt.Sprintf("failed: %s", errMsg)
}

// getClient returns an HTTP client for the subscription, with proxy if configured.
func getClient(sub *config.Subscription) *http.Client {
	if sub.Proxy == "" {
		return defaultHTTPClient
	}

	proxyURL, err := url.Parse(sub.Proxy)
	if err != nil {
		return defaultHTTPClient
	}

	return &http.Client{
		Timeout: 30 * time.Second,
		Transport: &http.Transport{
			Proxy: http.ProxyURL(proxyURL),
		},
	}
}

func parseDuration(s string) (time.Duration, error) {
	// s is in minutes: "30", "60", "1440" etc.
	minutes := 0
	if _, err := fmt.Sscanf(s, "%d", &minutes); err == nil && minutes > 0 {
		if minutes > 1440 {
			minutes = 1440
		}
		return time.Duration(minutes) * time.Minute, nil
	}
	return 0, fmt.Errorf("invalid interval: %s", s)
}
