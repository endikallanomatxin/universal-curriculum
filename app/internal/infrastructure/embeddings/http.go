// Package embeddings supports single-input HTTP endpoints with OpenAI or Ollama responses.
package embeddings

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"time"
)

type Client struct {
	slots                       chan struct{}
	endpoint, model, key, space string
	http                        *http.Client
}

func New(endpoint, model, key, revision string) (*Client, error) {
	u, err := url.Parse(endpoint)
	if err != nil || u.Host == "" || u.User != nil || u.RawQuery != "" || u.Fragment != "" || (u.Scheme != "https" && u.Scheme != "http") || model == "" {
		return nil, errors.New("set EMBEDDING_ENDPOINT to a full HTTP(S) endpoint and EMBEDDING_MODEL to a model name")
	}
	space, _ := json.Marshal([]string{endpoint, model, revision})
	return &Client{
		endpoint: endpoint, model: model, key: key, space: string(space),
		slots: make(chan struct{}, 8),
		http:  &http.Client{Timeout: 20 * time.Second, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }},
	}, nil
}

func (c *Client) Space() string { return c.space }

func (c *Client) Embed(ctx context.Context, text string) ([]float64, error) {
	// Do not queue unbounded work on a slow provider. Search falls back
	// to text and the asynchronous indexer retries on its next pass.
	select {
	case c.slots <- struct{}{}:
		defer func() { <-c.slots }()
	default:
		return nil, errors.New("embedding service busy")
	}
	body, err := json.Marshal(map[string]string{"model": c.model, "input": text})
	if err != nil {
		return nil, err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, c.endpoint, bytes.NewReader(body))
	if err != nil {
		return nil, err
	}
	req.Header.Set("Content-Type", "application/json")
	if c.key != "" {
		req.Header.Set("Authorization", "Bearer "+c.key)
	}
	resp, err := c.http.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode != 200 {
		return nil, fmt.Errorf("embedding service returned HTTP %d", resp.StatusCode)
	}
	var result struct {
		Data       []struct{ Embedding []float64 }
		Embeddings [][]float64
	}
	if err := json.NewDecoder(io.LimitReader(resp.Body, 4<<20)).Decode(&result); err != nil {
		return nil, errors.New("invalid embedding response")
	}
	if len(result.Data) == 1 {
		return result.Data[0].Embedding, nil
	}
	if len(result.Embeddings) == 1 {
		return result.Embeddings[0], nil
	}
	return nil, errors.New("expected a single embedding")
}
