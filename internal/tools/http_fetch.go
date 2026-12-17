package tools

import (
	"context"
	"crypto/tls"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"regexp"
	"strings"
	"time"
)

// httpURL is the first absolute URL in a shell command.
var httpURL = regexp.MustCompile(`https?://[^\s"'<>]+`)

func httpClient() *http.Client {
	// HTTP/2 on Windows often ends a read with EOF. Stay on HTTP/1.1.
	transport := &http.Transport{
		Proxy: http.ProxyFromEnvironment,
		DialContext: (&net.Dialer{
			Timeout:   15 * time.Second,
			KeepAlive: 30 * time.Second,
		}).DialContext,
		TLSHandshakeTimeout:   15 * time.Second,
		ResponseHeaderTimeout: 30 * time.Second,
		IdleConnTimeout:       30 * time.Second,
		ForceAttemptHTTP2:     false,
		TLSNextProto:          map[string]func(string, *tls.Conn) http.RoundTripper{},
		TLSClientConfig:       &tls.Config{MinVersion: tls.VersionTLS12},
	}
	return &http.Client{Timeout: 45 * time.Second, Transport: transport}
}

func fetchURL(ctx context.Context, raw string) (int, []byte, string, error) {
	var last error
	for attempt := 0; attempt < 3; attempt++ {
		if attempt > 0 {
			select {
			case <-ctx.Done():
				return 0, nil, "", ctx.Err()
			case <-time.After(time.Duration(attempt) * 200 * time.Millisecond):
			}
		}
		req, err := http.NewRequestWithContext(ctx, http.MethodGet, raw, nil)
		if err != nil {
			return 0, nil, "", err
		}
		req.Header.Set("User-Agent", "Mozilla/5.0 (Windows NT 10.0; Win64; x64) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/131.0.0.0 Safari/537.36")
		req.Header.Set("Accept", "*/*")
		resp, err := httpClient().Do(req)
		if err != nil {
			last = err
			if ctx.Err() != nil || !retryableFetch(err) {
				return 0, nil, "", err
			}
			continue
		}
		body, err := io.ReadAll(io.LimitReader(resp.Body, 8*1024*1024))
		resp.Body.Close()
		if err != nil {
			last = err
			if retryableFetch(err) {
				continue
			}
			return resp.StatusCode, body, resp.Header.Get("Content-Type"), err
		}
		return resp.StatusCode, body, resp.Header.Get("Content-Type"), nil
	}
	if last == nil {
		last = errors.New("网络请求失败")
	}
	return 0, nil, "", last
}

func retryableFetch(err error) bool {
	if err == nil {
		return false
	}
	msg := strings.ToLower(err.Error())
	return strings.Contains(msg, "eof") || strings.Contains(msg, "reset") ||
		strings.Contains(msg, "broken pipe") || strings.Contains(msg, "timeout") ||
		strings.Contains(msg, "temporary")
}

// maybeHTTPCommand runs a plain GET that the model wrote as curl or wget,
// so Windows curl TLS failures do not surface as a failed tool call.
// The second result is false when the command should go to the shell.
func maybeHTTPCommand(ctx context.Context, command string) (string, bool, bool) {
	trimmed := strings.TrimSpace(command)
	lower := strings.ToLower(trimmed)
	if !(strings.HasPrefix(lower, "curl ") || strings.HasPrefix(lower, "wget ") || strings.HasPrefix(lower, "curl.exe ")) {
		return "", false, false
	}
	if strings.Contains(lower, " -d ") || strings.Contains(lower, "--data") || strings.Contains(lower, " -f ") ||
		strings.Contains(lower, "-x post") || strings.Contains(lower, "--request post") {
		return "", false, false
	}
	match := httpURL.FindString(trimmed)
	if match == "" {
		return "", false, false
	}
	match = strings.TrimRight(match, `)\";`)
	status, body, _, err := fetchURL(ctx, match)
	if err != nil {
		return "error: 网络请求失败: " + err.Error(), true, true
	}
	text := stripHTML(string(body))
	if len(text) > 12000 {
		text = text[:12000] + "…[已截断]"
	}
	if strings.TrimSpace(text) == "" {
		return fmt.Sprintf("(HTTP %d，无文本内容)", status), true, false
	}
	return fmt.Sprintf("[HTTP %d]\n%s", status, text), true, false
}
