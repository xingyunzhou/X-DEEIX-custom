// Package websearch defines the application-facing contract for web search providers.
package websearch

import "context"

// SearchRequest describes one web search query.
type SearchRequest struct {
	Query          string
	NumResults     int
	IncludeDomains []string
	ExcludeDomains []string
}

// SearchResult is a single normalized search hit.
type SearchResult struct {
	Title         string
	URL           string
	PublishedDate string
	Author        string
	Text          string
	Highlights    []string
}

// SearchResponse is the normalized result of one web search call.
type SearchResponse struct {
	RequestID string
	Results   []SearchResult
}

// Client is the web search provider contract implemented by infrastructure adapters.
type Client interface {
	Search(ctx context.Context, apiKey string, req SearchRequest) (*SearchResponse, error)
}
