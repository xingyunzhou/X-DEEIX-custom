package conversation

import (
	"context"
	"encoding/json"
	"fmt"
	"strconv"
	"strings"
	"sync/atomic"

	portwebsearch "github.com/DEEIX-AI/DEEIX-Chat/backend/internal/ports/websearch"
	"go.uber.org/zap"
)

const (
	// webSearchUserSettingKey 用户设置键：本用户是否开启联网搜索（聊天输入框地球开关）。
	webSearchUserSettingKey = "chat.web_search"
	// platformWebSearchSettingEnabledKey 管理员开关：是否启用 Exa 联网搜索工具。
	platformWebSearchSettingEnabledKey = "exa_enabled"
	// platformWebSearchSettingAPIKeysKey 管理员配置的 Exa API Key 列表（JSON 数组：[{key,note}]）。
	platformWebSearchSettingAPIKeysKey = "exa_api_keys"
	// platformWebSearchSettingDefaultResultsKey 未指定 numResults 时的默认返回条数。
	platformWebSearchSettingDefaultResultsKey = "web_search_default_results"
	// platformWebSearchSettingMaxResultsKey 单次搜索允许的最大返回条数（Exa 公开上限 100）。
	platformWebSearchSettingMaxResultsKey = "web_search_max_results"

	platformWebSearchFallbackDefaultResults = 5
	platformWebSearchFallbackMaxResults     = 10
	platformWebSearchHardMaxResults         = 100
)

// platformWebSearchKeyCursor 用于在多个 Exa API Key 之间轮换，避免单 key 触发限流。
var platformWebSearchKeyCursor atomic.Uint64

type webSearchAPIKeySetting struct {
	Key  string `json:"key"`
	Note string `json:"note,omitempty"`
}

// parseWebSearchAPIKeys 解析 Exa API Key 配置（JSON 数组 [{key,note}]）。
func parseWebSearchAPIKeys(raw string) []webSearchAPIKeySetting {
	value := strings.TrimSpace(raw)
	if value == "" {
		return nil
	}
	var items []webSearchAPIKeySetting
	if err := json.Unmarshal([]byte(value), &items); err != nil {
		return nil
	}
	result := make([]webSearchAPIKeySetting, 0, len(items))
	for _, item := range items {
		key := strings.TrimSpace(item.Key)
		if key == "" {
			continue
		}
		result = append(result, webSearchAPIKeySetting{Key: key, Note: strings.TrimSpace(item.Note)})
	}
	return result
}

func parseWebSearchSettingInt(raw string, fallback int) int {
	value, err := strconv.Atoi(strings.TrimSpace(raw))
	if err != nil || value <= 0 {
		return fallback
	}
	return value
}

// resolveWebSearchResultLimits 解析并校正管理员配置的默认/最大返回条数。
func resolveWebSearchResultLimits(values map[string]string) (int, int) {
	defaultResults := parseWebSearchSettingInt(values[platformWebSearchSettingDefaultResultsKey], platformWebSearchFallbackDefaultResults)
	maxResults := parseWebSearchSettingInt(values[platformWebSearchSettingMaxResultsKey], platformWebSearchFallbackMaxResults)
	if maxResults > platformWebSearchHardMaxResults {
		maxResults = platformWebSearchHardMaxResults
	}
	if defaultResults > maxResults {
		defaultResults = maxResults
	}
	return defaultResults, maxResults
}

func buildWebSearchToolDescription(defaultResults int, maxResults int) string {
	return fmt.Sprintf("Search the live web for up-to-date information and return relevant pages with title, URL, publish date, highlights and snippet. "+
		"Use this when the user asks about recent events, current facts, or any question that needs real-time web information. "+
		"Returns up to %d results (default %d).", maxResults, defaultResults)
}

func buildWebSearchToolInputSchema(defaultResults int, maxResults int) json.RawMessage {
	return json.RawMessage(fmt.Sprintf(`{
		"type":"object","properties":{
			"query":{"type":"string","description":"Natural language search query"},
			"numResults":{"type":"integer","minimum":1,"maximum":%d,"description":"Number of results to return (default %d, max %d)"},
			"includeDomains":{"type":"array","items":{"type":"string"},"description":"Optional list of domains to include"},
			"excludeDomains":{"type":"array","items":{"type":"string"},"description":"Optional list of domains to exclude"}
		},"required":["query"]
	}`, maxResults, defaultResults, maxResults))
}

func nextWebSearchAPIKey(keys []webSearchAPIKeySetting) string {
	if len(keys) == 0 {
		return ""
	}
	index := platformWebSearchKeyCursor.Add(1) % uint64(len(keys))
	return keys[index].Key
}

// webSearchEnabledForUser 读取用户的联网搜索开关（chat.web_search），缺失或读取失败时关闭。
func (s *Service) webSearchEnabledForUser(ctx context.Context, userID uint) bool {
	if s == nil || s.repo == nil || userID == 0 {
		return false
	}
	value, err := s.getUserSettingCached(ctx, userID, webSearchUserSettingKey)
	if err != nil {
		return false
	}
	return strings.EqualFold(strings.TrimSpace(value), "true")
}

// platformWebSearch 平台 web_search 工具执行体：通过 Exa Search API 检索实时网络内容。
// 仅在管理员启用 exa_enabled 且配置了 exa_api_keys、并且用户开启联网开关时注入并执行。
func (s *Service) platformWebSearch(ctx context.Context, call platformToolCallContext) (string, error) {
	if s.webSearchClient == nil {
		return "", fmt.Errorf("web_search is unavailable: search provider is not configured")
	}
	if s.platformToolsSettings == nil {
		return "", fmt.Errorf("web_search is unavailable: platform settings are not configured")
	}
	var args struct {
		Query          string   `json:"query"`
		NumResults     int      `json:"numResults"`
		IncludeDomains []string `json:"includeDomains"`
		ExcludeDomains []string `json:"excludeDomains"`
	}
	if err := decodePlatformArgs(call.Arguments, &args); err != nil {
		return "", err
	}
	query := strings.TrimSpace(args.Query)
	if query == "" {
		return "", fmt.Errorf("web_search requires a non-empty query")
	}
	values, err := s.platformToolsSettings.RuntimeValuesByNamespace(ctx, platformToolsNamespace)
	if err != nil {
		if s.logger != nil {
			s.logger.Warn("web_search_settings_read_failed",
				zap.String("trace_id", traceIDFromContext(ctx)),
				zap.Error(err),
			)
		}
		return "", fmt.Errorf("web_search is unavailable: settings read failed")
	}
	if strings.TrimSpace(values[platformWebSearchSettingEnabledKey]) != "true" {
		return "", fmt.Errorf("web_search is disabled by the administrator")
	}
	defaultResults, maxResults := resolveWebSearchResultLimits(values)
	numResults := args.NumResults
	if numResults <= 0 {
		numResults = defaultResults
	}
	if numResults > maxResults {
		numResults = maxResults
	}
	keys := parseWebSearchAPIKeys(values[platformWebSearchSettingAPIKeysKey])
	apiKey := nextWebSearchAPIKey(keys)
	if apiKey == "" {
		return "", fmt.Errorf("web_search is unavailable: no API key configured")
	}

	result, err := s.webSearchClient.Search(ctx, apiKey, portwebsearch.SearchRequest{
		Query:          query,
		NumResults:     numResults,
		IncludeDomains: args.IncludeDomains,
		ExcludeDomains: args.ExcludeDomains,
	})
	if err != nil {
		if s.logger != nil {
			s.logger.Warn("web_search_failed",
				zap.String("trace_id", traceIDFromContext(ctx)),
				zap.String("query", query),
				zap.Error(err),
			)
		}
		return "", fmt.Errorf("web_search failed: %v", err)
	}
	items := make([]map[string]interface{}, 0, len(result.Results))
	for _, item := range result.Results {
		entry := map[string]interface{}{
			"title": item.Title,
			"url":   item.URL,
		}
		if item.PublishedDate != "" {
			entry["publishedDate"] = item.PublishedDate
		}
		if item.Author != "" {
			entry["author"] = item.Author
		}
		if len(item.Highlights) > 0 {
			entry["highlights"] = item.Highlights
		}
		if item.Text != "" {
			entry["text"] = item.Text
		}
		items = append(items, entry)
	}
	payload := map[string]interface{}{
		"query":   query,
		"count":   len(items),
		"results": items,
	}
	if len(items) == 0 {
		payload["message"] = "No results found for this query."
	}
	return marshalPlatformResult(payload)
}
