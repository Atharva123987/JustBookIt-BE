// Package embedding turns a search text into an embedding vector with the same
// OpenRouter embedding model the AI layer uses for movie knowledge chunks, so
// GET /movie can run the vector half of the combined search itself.
package embedding

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"time"
)

// ErrNotConfigured means no API key or model is set, so callers should fall
// back to text-only search.
var ErrNotConfigured = errors.New("embedding provider not configured")

type Client struct {
	URL    string
	APIKey string
	Model  string
	HTTP   *http.Client
}

func NewClient(url, apiKey, model string) *Client {
	return &Client{URL: url, APIKey: apiKey, Model: model, HTTP: &http.Client{Timeout: 20 * time.Second}}
}

type response struct {
	Data []struct {
		Embedding []float32 `json:"embedding"`
	} `json:"data"`
}

// Embed returns the embedding of text. It retries once on 429 / 5xx.
func (c *Client) Embed(ctx context.Context, text string) ([]float32, error) {
	if c == nil || c.APIKey == "" || c.Model == "" || c.URL == "" {
		return nil, ErrNotConfigured
	}
	body, _ := json.Marshal(map[string]string{"model": c.Model, "input": text, "encodingFormat": "float"})
	var lastErr error
	for attempt := 0; attempt < 2; attempt++ {
		req, err := http.NewRequestWithContext(ctx, http.MethodPost, c.URL, bytes.NewReader(body))
		if err != nil {
			return nil, err
		}
		req.Header.Set("Content-Type", "application/json")
		req.Header.Set("Authorization", "Bearer "+c.APIKey)
		resp, err := c.HTTP.Do(req)
		if err != nil {
			lastErr = err
			continue
		}
		var out response
		decodeErr := json.NewDecoder(resp.Body).Decode(&out)
		resp.Body.Close()
		if resp.StatusCode == http.StatusTooManyRequests || resp.StatusCode >= 500 {
			lastErr = fmt.Errorf("embedding provider returned %d", resp.StatusCode)
			continue
		}
		if resp.StatusCode != http.StatusOK {
			return nil, fmt.Errorf("embedding provider returned %d", resp.StatusCode)
		}
		if decodeErr != nil {
			return nil, decodeErr
		}
		if len(out.Data) == 0 || len(out.Data[0].Embedding) == 0 {
			return nil, errors.New("embedding provider returned no embedding")
		}
		return out.Data[0].Embedding, nil
	}
	return nil, lastErr
}
