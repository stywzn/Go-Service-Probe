package tools

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"sync"
	"time"

	"go-service-probe/internal/llm"
)

// HTTPStressArgs defines the JSON structure expected from the LLM
type HTTPStressArgs struct {
	TargetURL   string `json:"target_url"`
	Method      string `json:"method"`
	Concurrency int    `json:"concurrency"`
	DurationSec int    `json:"duration_sec"`
}

// HTTPStressTool implements the AgentTool interface
type HTTPStressTool struct{}

func (t *HTTPStressTool) Name() string {
	return "http_stress_tester"
}

func (t *HTTPStressTool) Description() string {
	return "A generic HTTP stress testing tool. Use this to benchmark any API endpoint or reproduce high-load scenarios."
}

// GetParameters returns the JSON schema for LLM input validation
func (t *HTTPStressTool) GetParameters() any {
	return map[string]any{
		"type": "object",
		"properties": map[string]any{
			"target_url":   map[string]any{"type": "string", "description": "The URL to test"},
			"method":       map[string]any{"type": "string", "description": "HTTP method (e.g., GET, POST)"},
			"concurrency":  map[string]any{"type": "integer", "description": "Number of concurrent workers"},
			"duration_sec": map[string]any{"type": "integer", "description": "Test duration in seconds"},
		},
		"required": []string{"target_url", "method", "concurrency", "duration_sec"},
	}
}

// ToLLMDefinition converts the tool metadata into the standard LLM API format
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

// Execute performs the actual stress test using goroutines
func (t *HTTPStressTool) Execute(ctx context.Context, argsJSON string) (string, error) {
	var args HTTPStressArgs
	if err := json.Unmarshal([]byte(argsJSON), &args); err != nil {
		return "", fmt.Errorf("argument parsing failed: %v", err)
	}

	// Safety limits to prevent accidental DDoS
	if args.Concurrency > 1000 {
		args.Concurrency = 1000
	}
	if args.DurationSec > 60 {
		args.DurationSec = 60
	}

	fmt.Printf("[HTTPStressTool] Executing test on %s (C=%d, D=%ds)\n", args.TargetURL, args.Concurrency, args.DurationSec)

	var wg sync.WaitGroup
	timeout := time.After(time.Duration(args.DurationSec) * time.Second)
	results := make(chan int, args.Concurrency*100)

	// Launch concurrent workers
	for i := 0; i < args.Concurrency; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			client := &http.Client{Timeout: 3 * time.Second}
			req, _ := http.NewRequest(args.Method, args.TargetURL, nil)

			for {
				select {
				case <-ctx.Done():
					return
				case <-timeout:
					return
				default:
					resp, err := client.Do(req)
					if err != nil {
						results <- 500
					} else {
						results <- resp.StatusCode
						resp.Body.Close()
					}
				}
			}
		}()
	}

	wg.Wait()
	close(results)

	// Aggregate results
	statusCounts := make(map[int]int)
	totalReq := 0
	for code := range results {
		statusCounts[code]++
		totalReq++
	}

	qps := 0
	if args.DurationSec > 0 {
		qps = totalReq / args.DurationSec
	}

	report := map[string]any{
		"target":           args.TargetURL,
		"total_requests":   totalReq,
		"qps":              qps,
		"status_breakdown": statusCounts,
	}

	respBytes, _ := json.Marshal(report)
	return string(respBytes), nil
}
