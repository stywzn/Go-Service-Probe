package tools

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"sync"
	"time"

	"go-service-probe/internal/llm"
	"go-service-probe/internal/logger"
)

// HTTPStressArgs defines the JSON structure expected from the LLM
type HTTPStressArgs struct {
	TargetURL   string `json:"target_url"`
	Method      string `json:"method"`
	Concurrency int    `json:"concurrency"`
	DurationSec int    `json:"duration_sec"`
}

// HTTPStressTool implements concurrent HTTP load testing
type HTTPStressTool struct{}

func (t *HTTPStressTool) Name() string { return "http_stress_tester" }

func (t *HTTPStressTool) Description() string {
	return "Perform HTTP stress/load testing against any endpoint. Use this to benchmark APIs, reproduce high-load scenarios, or verify gateway rate limiting and circuit breaker behavior."
}

func (t *HTTPStressTool) GetParameters() any {
	return map[string]any{
		"type": "object",
		"properties": map[string]any{
			"target_url":   map[string]any{"type": "string", "description": "The full URL to stress test (e.g. http://localhost:8080/api/v1/health)"},
			"method":       map[string]any{"type": "string", "description": "HTTP method: GET, POST, PUT, DELETE"},
			"concurrency":  map[string]any{"type": "integer", "description": "Number of concurrent goroutines (max 1000)"},
			"duration_sec": map[string]any{"type": "integer", "description": "Test duration in seconds (max 120)"},
		},
		"required": []string{"target_url", "method", "concurrency", "duration_sec"},
	}
}

func (t *HTTPStressTool) ToLLMDefinition() llm.ToolDefinition {
	return llm.ToolDefinition{
		Type: "function",
		Function: llm.FunctionDefinition{
			Name:        t.Name(),
			Description: t.Description(),
			Parameters:  t.GetParameters(),
		},
	}
}

// Execute runs the actual stress test using goroutines
func (t *HTTPStressTool) Execute(ctx context.Context, argsJSON string) (string, error) {
	var args HTTPStressArgs
	if err := json.Unmarshal([]byte(argsJSON), &args); err != nil {
		return "", fmt.Errorf("argument parsing failed: %w", err)
	}

	// Safety caps
	if args.Concurrency <= 0 {
		args.Concurrency = 10
	}
	if args.Concurrency > 1000 {
		args.Concurrency = 1000
	}
	if args.DurationSec <= 0 {
		args.DurationSec = 10
	}
	if args.DurationSec > 120 {
		args.DurationSec = 120
	}
	if args.Method == "" {
		args.Method = "GET"
	}

	log := logger.Ctx(ctx)
	log.Info("starting HTTP stress test",
		"target", args.TargetURL,
		"concurrency", args.Concurrency,
		"duration_sec", args.DurationSec,
		"method", args.Method,
	)

	startTime := time.Now()
	timeoutCtx, cancel := context.WithTimeout(ctx, time.Duration(args.DurationSec)*time.Second)
	defer cancel()

	var (
		wg           sync.WaitGroup
		mu           sync.Mutex
		statusCounts = make(map[int]int)
		totalReq     int
		totalLatency time.Duration
	)

	for i := 0; i < args.Concurrency; i++ {
		wg.Add(1)
		go func(workerID int) {
			defer wg.Done()
			client := &http.Client{Timeout: 5 * time.Second}

			for {
				select {
				case <-timeoutCtx.Done():
					return
				default:
					req, err := http.NewRequestWithContext(timeoutCtx, args.Method, args.TargetURL, nil)
					if err != nil {
						return
					}

					reqStart := time.Now()
					resp, err := client.Do(req)
					latency := time.Since(reqStart)

					statusCode := 0
					if err == nil {
						statusCode = resp.StatusCode
						resp.Body.Close()
					} else {
						statusCode = 599 // network error
					}

					mu.Lock()
					statusCounts[statusCode]++
					totalReq++
					totalLatency += latency
					mu.Unlock()
				}
			}
		}(i)
	}

	wg.Wait()
	elapsed := time.Since(startTime).Seconds()

	qps := 0.0
	avgLatencyMs := 0.0
	if elapsed > 0 {
		qps = float64(totalReq) / elapsed
	}
	if totalReq > 0 {
		avgLatencyMs = float64(totalLatency.Milliseconds()) / float64(totalReq)
	}

	// Count errors
	errorCount := 0
	for code, count := range statusCounts {
		if code >= 500 || code == 0 || code == 599 {
			errorCount += count
		}
	}

	errorRate := 0.0
	if totalReq > 0 {
		errorRate = float64(errorCount) / float64(totalReq) * 100
	}

	report := map[string]any{
		"target":           args.TargetURL,
		"method":           args.Method,
		"concurrency":      args.Concurrency,
		"duration_sec":     elapsed,
		"total_requests":   totalReq,
		"qps":              fmt.Sprintf("%.2f", qps),
		"avg_latency_ms":   fmt.Sprintf("%.2f", avgLatencyMs),
		"error_rate_pct":   fmt.Sprintf("%.2f", errorRate),
		"status_breakdown": statusCounts,
	}

	log.Info("stress test complete",
		"total_requests", totalReq,
		"qps", qps,
		"error_rate_pct", errorRate,
	)

	respBytes, _ := json.Marshal(report)
	return string(respBytes), nil
}
