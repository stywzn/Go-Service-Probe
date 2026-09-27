package tools

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"time"

	"go-service-probe/internal/llm"
	"go-service-probe/internal/logger"
)

// PrometheusArgs defines the JSON structure expected from the LLM
type PrometheusArgs struct {
	Query string `json:"query"`
	Step  string `json:"step,omitempty"` // e.g. "30s", "1m"
}

// PrometheusResult is the raw API response from Prometheus
type PrometheusResult struct {
	Status string `json:"status"`
	Data   struct {
		ResultType string `json:"resultType"`
		Result     []struct {
			Metric map[string]string `json:"metric"`
			Value  []any             `json:"value"` // [timestamp, value_string]
		} `json:"result"`
	} `json:"data"`
	ErrorType string `json:"errorType,omitempty"`
	Error     string `json:"error,omitempty"`
}

// PrometheusQueryTool queries Prometheus metrics
type PrometheusQueryTool struct {
	BaseURL    string
	httpClient *http.Client
}

func NewPrometheusQueryTool(baseURL string) *PrometheusQueryTool {
	return &PrometheusQueryTool{
		BaseURL: baseURL,
		httpClient: &http.Client{
			Timeout: 10 * time.Second,
		},
	}
}

func (t *PrometheusQueryTool) Name() string { return "query_prometheus" }

func (t *PrometheusQueryTool) Description() string {
	return "Query Prometheus metrics using PromQL. Use this to check service health, error rates, latency, QPS, CPU/memory usage, or any instrumented metric. Essential for SRE diagnostics and capacity planning."
}

func (t *PrometheusQueryTool) GetParameters() any {
	return map[string]any{
		"type": "object",
		"properties": map[string]any{
			"query": map[string]any{
				"type":        "string",
				"description": "PromQL query expression. Examples: 'up{job=\"gateway\"}', 'rate(http_requests_total[5m])', 'histogram_quantile(0.99, rate(http_request_duration_seconds_bucket[5m]))'",
			},
			"step": map[string]any{
				"type":        "string",
				"description": "Optional step interval for range queries (e.g. '30s', '1m', '5m'). Leave empty for instant query.",
			},
		},
		"required": []string{"query"},
	}
}

func (t *PrometheusQueryTool) ToLLMDefinition() llm.ToolDefinition {
	return llm.ToolDefinition{
		Type: "function",
		Function: llm.FunctionDefinition{
			Name:        t.Name(),
			Description: t.Description(),
			Parameters:  t.GetParameters(),
		},
	}
}

// Execute queries Prometheus instant query API
func (t *PrometheusQueryTool) Execute(ctx context.Context, argsJSON string) (string, error) {
	var args PrometheusArgs
	if err := json.Unmarshal([]byte(argsJSON), &args); err != nil {
		return "", fmt.Errorf("argument parsing failed: %w", err)
	}

	log := logger.Ctx(ctx)
	log.Info("querying Prometheus", "query", args.Query)

	queryURL := fmt.Sprintf("%s/api/v1/query", t.BaseURL)
	params := url.Values{}
	params.Set("query", args.Query)

	req, err := http.NewRequestWithContext(ctx, "GET", queryURL+"?"+params.Encode(), nil)
	if err != nil {
		return t.mockResponse(args.Query, "request creation failed")
	}

	resp, err := t.httpClient.Do(req)
	if err != nil {
		log.Info("Prometheus unavailable, returning mock data", "error", err.Error())
		return t.mockResponse(args.Query, err.Error())
	}
	defer resp.Body.Close()

	body, err := io.ReadAll(resp.Body)
	if err != nil {
		return t.mockResponse(args.Query, "read body failed")
	}

	var promResult PrometheusResult
	if err := json.Unmarshal(body, &promResult); err != nil {
		return t.mockResponse(args.Query, "parse response failed")
	}

	if promResult.Status == "error" {
		return "", fmt.Errorf("Prometheus query error [%s]: %s", promResult.ErrorType, promResult.Error)
	}

	// Simplify result for LLM consumption
	simplified := make([]map[string]any, 0, len(promResult.Data.Result))
	for _, r := range promResult.Data.Result {
		entry := map[string]any{
			"labels": r.Metric,
		}
		if len(r.Value) == 2 {
			entry["value"] = r.Value[1]
			entry["timestamp"] = r.Value[0]
		}
		simplified = append(simplified, entry)
	}

	result := map[string]any{
		"query":       args.Query,
		"result_type": promResult.Data.ResultType,
		"results":     simplified,
		"source":      "real",
	}

	log.Info("Prometheus query complete", "result_count", len(simplified))

	respBytes, _ := json.Marshal(result)
	return string(respBytes), nil
}

func (t *PrometheusQueryTool) mockResponse(query, reason string) (string, error) {
	result := map[string]any{
		"query":  query,
		"source": "mock",
		"note":   fmt.Sprintf("Prometheus unavailable (%s), returning sample data", reason),
		"results": []map[string]any{
			{
				"labels": map[string]string{"job": "gateway", "instance": "localhost:8080"},
				"value":  "1",
			},
		},
	}
	respBytes, _ := json.Marshal(result)
	return string(respBytes), nil
}
