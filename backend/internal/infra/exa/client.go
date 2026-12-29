// Package exa implements the Exa web search API client.
// API reference: https://exa.ai/docs/reference/search
package exa

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strings"
	"time"

	platformtracing "github.com/DEEIX-AI/DEEIX-Chat/backend/internal/infra/observability/tracing"
	"github.com/DEEIX-AI/DEEIX-Chat/backend/internal/infra/outboundhttp"
	portwebsearch "github.com/DEEIX-AI/DEEIX-Chat/backend/internal/ports/websearch"
	"github.com/DEEIX-AI/DEEIX-Chat/backend/internal/shared/security"
)

const (
	apiBaseURL        = "https://api.exa.ai"
	searchEndpoint    = apiBaseURL + "/search"
	defaultTimeout    = 25 * time.Second
	connectTimeout    = 10 * time.Second
	maxResponseBytes  = 8 << 20
	maxResults        = 10
	maxTextCharacters = 1500
)

// Client calls the Exa Search API with a fixed official endpoint.
type Client struct {
	httpClients *outboundhttp.Pool
}

// New creates an Exa client bound to the configured outbound security policy.
func New(outboundPolicy security.OutboundPolicy) *Client {
	return &Client{
		httpClients: outboundhttp.NewPool(outboundPolicy, outboundhttp.DefaultCacheLimit, func(policy security.OutboundPolicy, trustedOrigin string, variant string) (outboundhttp.ManagedClient, error) {
			return newExaHTTPClient(policy, outboundPolicy, trustedOrigin)
		}),
	}
}

func newExaHTTPClient(policy security.OutboundPolicy, redirectPolicy security.OutboundPolicy, trustedOrigin string) (outboundhttp.ManagedClient, error) {
	transport := security.NewOutboundHTTPTransport(policy, connectTimeout)
	client := &http.Client{Transport: platformtracing.NewHTTPTransport(transport)}
	if trustedOrigin != "" {
		client.CheckRedirect = outboundhttp.NewRedirectPolicy(redirectPolicy, trustedOrigin, "Exa API request")
	}
	return outboundhttp.ManagedClient{Client: client, CloseIdleConnections: transport.CloseIdleConnections}, nil
}

type searchRequestBody struct {
	Query          string                 `json:"query"`
	Type           string                 `json:"type"`
	NumResults     int                    `json:"numResults"`
	IncludeDomains []string               `json:"includeDomains,omitempty"`
	ExcludeDomains []string               `json:"excludeDomains,omitempty"`
	Contents       searchContentsSettings `json:"contents"`
}

type searchContentsSettings struct {
	Text       searchTextSettings `json:"text"`
	Highlights bool               `json:"highlights"`
}

type searchTextSettings struct {
	MaxCharacters int `json:"maxCharacters"`
}

type searchResponseBody struct {
	RequestID string               `json:"requestId"`
	Results   []searchResponseItem `json:"results"`
}

type searchResponseItem struct {
	Title         string   `json:"title"`
	URL           string   `json:"url"`
	PublishedDate string   `json:"publishedDate"`
	Author        string   `json:"author"`
	Text          string   `json:"text"`
	Highlights    []string `json:"highlights"`
}

type errorEnvelope struct {
	RequestID string `json:"requestId"`
	Error     string `json:"error"`
	Tag       string `json:"tag"`
}

// Search performs a web search with the given API key and normalizes the response.
func (c *Client) Search(ctx context.Context, apiKey string, input portwebsearch.SearchRequest) (*portwebsearch.SearchResponse, error) {
	if c == nil || c.httpClients == nil {
		return nil, fmt.Errorf("exa: client is not configured")
	}
	query := strings.TrimSpace(input.Query)
	if query == "" {
		return nil, fmt.Errorf("exa: query is required")
	}
	apiKey = strings.TrimSpace(apiKey)
	if apiKey == "" {
		return nil, fmt.Errorf("exa: api key is required")
	}
	numResults := input.NumResults
	if numResults <= 0 {
		numResults = 5
	}
	if numResults > maxResults {
		numResults = maxResults
	}
	includeDomains := normalizeDomains(input.IncludeDomains)
	excludeDomains := normalizeDomains(input.ExcludeDomains)

	body, err := json.Marshal(searchRequestBody{
		Query:          query,
		Type:           "auto",
		NumResults:     numResults,
		IncludeDomains: includeDomains,
		ExcludeDomains: excludeDomains,
		Contents: searchContentsSettings{
			Text:       searchTextSettings{MaxCharacters: maxTextCharacters},
			Highlights: true,
		},
	})
	if err != nil {
		return nil, fmt.Errorf("exa: encode request: %w", err)
	}

	requestCtx, cancel := context.WithTimeout(ctx, defaultTimeout)
	defer cancel()
	req, err := http.NewRequestWithContext(requestCtx, http.MethodPost, searchEndpoint, bytes.NewReader(body))
	if err != nil {
		return nil, fmt.Errorf("exa: build request: %w", err)
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("x-api-key", apiKey)

	resp, err := c.httpClients.Do(req, apiBaseURL, "")
	if err != nil {
		return nil, fmt.Errorf("exa: http request: %w", err)
	}
	defer resp.Body.Close() //nolint:errcheck

	respBody, err := io.ReadAll(io.LimitReader(resp.Body, maxResponseBytes))
	if err != nil {
		return nil, fmt.Errorf("exa: read response: %w", err)
	}
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		var envelope errorEnvelope
		if json.Unmarshal(respBody, &envelope) == nil && strings.TrimSpace(envelope.Error) != "" {
			return nil, fmt.Errorf("exa: search failed (status %d): %s", resp.StatusCode, strings.TrimSpace(envelope.Error))
		}
		return nil, fmt.Errorf("exa: search failed (status %d): %s", resp.StatusCode, truncatePreview(string(respBody), 300))
	}
	var parsed searchResponseBody
	if err := json.Unmarshal(respBody, &parsed); err != nil {
		return nil, fmt.Errorf("exa: decode response: %w", err)
	}
	results := make([]portwebsearch.SearchResult, 0, len(parsed.Results))
	for _, item := range parsed.Results {
		results = append(results, portwebsearch.SearchResult{
			Title:         strings.TrimSpace(item.Title),
			URL:           strings.TrimSpace(item.URL),
			PublishedDate: strings.TrimSpace(item.PublishedDate),
			Author:        strings.TrimSpace(item.Author),
			Text:          strings.TrimSpace(item.Text),
			Highlights:    item.Highlights,
		})
	}
	return &portwebsearch.SearchResponse{
		RequestID: strings.TrimSpace(parsed.RequestID),
		Results:   results,
	}, nil
}

func normalizeDomains(values []string) []string {
	result := make([]string, 0, len(values))
	for _, value := range values {
		trimmed := strings.TrimSpace(value)
		if trimmed == "" {
			continue
		}
		result = append(result, trimmed)
	}
	if len(result) == 0 {
		return nil
	}
	return result
}

func truncatePreview(value string, limit int) string {
	trimmed := strings.TrimSpace(value)
	runes := []rune(trimmed)
	if limit <= 0 || len(runes) <= limit {
		return trimmed
	}
	return string(runes[:limit]) + "…"
}
