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
	"io"
	"net/http"
	"time"
)

// ErrNotConfigured means no API key or model is set, so callers should fall
// back to text-only search.
var ErrNotConfigured = errors.New("embedding provider not configured")

// Both attempts together must stay well under the AI layer's 15 second limit for
// GET /movie, or a slow provider would fail the whole search instead of only its
// vector half.
const requestTimeout = 4 * time.Second

// queryPrefix tells the embedding model that the text is a search, not a movie
// description. Without it the model ranks the wrong movies first. The AI layer stores
// movies with the matching "passage: " prefix (api_client/embedding_client.py).
const queryPrefix = "query: "

type Client struct {
	URL    string
	APIKey string
	Model  string
	HTTP   *http.Client
}

func NewClient(url, apiKey, model string) *Client {
	return &Client{URL: url, APIKey: apiKey, Model: model, HTTP: &http.Client{Timeout: requestTimeout}}
}

type response struct {
	Data []struct {
		Embedding []float32 `json:"embedding"`
	} `json:"data"`
}

// EmbedQuery returns the embedding of a search text. It retries once on 429 / 5xx.
func (c *Client) EmbedQuery(ctx context.Context, text string) ([]float32, error) {
	if c == nil || c.APIKey == "" || c.Model == "" || c.URL == "" {
		return nil, ErrNotConfigured
	}
	body, _ := json.Marshal(map[string]string{"model": c.Model, "input": queryPrefix + text, "encodingFormat": "float"})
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
		raw, readErr := io.ReadAll(io.LimitReader(resp.Body, 5<<20))
		resp.Body.Close()
		if readErr != nil {
			lastErr = readErr
			continue
		}
		if resp.StatusCode == http.StatusTooManyRequests || resp.StatusCode >= 500 {
			lastErr = fmt.Errorf("embedding provider returned %d", resp.StatusCode)
			continue
		}
		if resp.StatusCode != http.StatusOK {
			return nil, fmt.Errorf("%s returned %d: %.300s", c.Model, resp.StatusCode, raw)
		}
		var out response
		if err := json.Unmarshal(raw, &out); err != nil {
			return nil, err
		}
		if len(out.Data) == 0 || len(out.Data[0].Embedding) == 0 {
			return nil, errors.New("embedding provider returned no embedding")
		}
		return out.Data[0].Embedding, nil
	}
	return nil, lastErr
}
