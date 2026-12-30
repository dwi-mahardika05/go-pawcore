// Package translator calls a translation API described entirely by configuration.
package translator

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strconv"
	"strings"
	"time"
)

// Config describes one request. Headers and Body may use {{api_key}}, {{text}},
// {{source}} and {{target}}. ResponsePath is a dot path such as "translations.0.text".
type Config struct {
	URL          string            `json:"url"`
	Headers      map[string]string `json:"headers"`
	Body         string            `json:"body"`
	ResponsePath string            `json:"response_path"`
	APIKey       string            `json:"api_key,omitempty"`
}

// Redirects are not followed, so the API key is only ever sent to the configured host.
var client = &http.Client{
	Timeout:       15 * time.Second,
	CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
}

// Translate translates one text.
func Translate(ctx context.Context, c Config, text, source, target string) (string, error) {
	vars := strings.NewReplacer("{{api_key}}", c.APIKey, "{{text}}", text, "{{source}}", source, "{{target}}", target)
	var body any
	if err := json.Unmarshal([]byte(c.Body), &body); err != nil {
		return "", fmt.Errorf("body template: %w", err)
	}
	// Values are replaced after parsing, so quotes in a text cannot break the JSON.
	payload, err := json.Marshal(fill(body, vars))
	if err != nil {
		return "", err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, c.URL, bytes.NewReader(payload))
	if err != nil {
		return "", err
	}
	req.Header.Set("Content-Type", "application/json")
	for k, v := range c.Headers {
		req.Header.Set(k, vars.Replace(v))
	}
	res, err := client.Do(req)
	if err != nil {
		return "", err
	}
	defer res.Body.Close()
	if res.StatusCode != http.StatusOK {
		return "", fmt.Errorf("translation API answered %d", res.StatusCode)
	}
	var out any
	if err := json.NewDecoder(io.LimitReader(res.Body, 1<<20)).Decode(&out); err != nil {
		return "", err
	}
	for _, part := range strings.Split(c.ResponsePath, ".") {
		switch node := out.(type) {
		case map[string]any:
			out = node[part]
		case []any:
			i, err := strconv.Atoi(part)
			if err != nil || i < 0 || i >= len(node) {
				return "", fmt.Errorf("response path %q not found", c.ResponsePath)
			}
			out = node[i]
		default:
			out = nil
		}
	}
	s, ok := out.(string)
	if !ok || s == "" {
		return "", fmt.Errorf("response path %q not found", c.ResponsePath)
	}
	return s, nil
}

func fill(v any, vars *strings.Replacer) any {
	switch node := v.(type) {
	case string:
		return vars.Replace(node)
	case []any:
		for i := range node {
			node[i] = fill(node[i], vars)
		}
	case map[string]any:
		for k := range node {
			node[k] = fill(node[k], vars)
		}
	}
	return v
}
