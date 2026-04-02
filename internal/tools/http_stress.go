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

	// 安全限制
	if args.Concurrency > 1000 {
		args.Concurrency = 1000
	}
	if args.DurationSec > 60 {
		args.DurationSec = 60
	}

	fmt.Printf("[HTTPStressTool] Executing test on %s (C=%d, D=%ds)\n", args.TargetURL, args.Concurrency, args.DurationSec)

	// ==========================================
	// 修复 1: 将传入的 Ctrl+C Context 与 倒计时超时 完美结合
	// ==========================================
	timeoutCtx, cancel := context.WithTimeout(ctx, time.Duration(args.DurationSec)*time.Second)
	defer cancel()

	var wg sync.WaitGroup

	// ==========================================
	// 修复 2: 废弃 Channel，改用 Mutex 防死锁
	// ==========================================
	var mu sync.Mutex
	statusCounts := make(map[int]int)
	totalReq := 0

	// 启动并发大军
	for i := 0; i < args.Concurrency; i++ {
		wg.Add(1)
		go func(workerID int) {
			defer wg.Done()

			// 每个协程自己独立的短超时 Client，防止单次请求卡死
			client := &http.Client{Timeout: 3 * time.Second}

			for {
				select {
				case <-timeoutCtx.Done():
					// 重点：检查到底是时间到了，还是人手按了 Ctrl+C
					if timeoutCtx.Err() == context.Canceled {
						fmt.Printf("⚠️ Worker [%d] stopping safely due to manual cancellation (Ctrl+C)\n", workerID)
					}
					return // 安全退出当前打工协程

				default:
					// ==========================================
					// 修复 3: 请求必须绑上 Context，拔网线瞬间中断！
					// ==========================================
					req, err := http.NewRequestWithContext(timeoutCtx, args.Method, args.TargetURL, nil)
					if err != nil {
						return
					}

					resp, err := client.Do(req)

					statusCode := 500
					if err == nil {
						statusCode = resp.StatusCode
						resp.Body.Close()
					}

					// 加锁统计结果，绝对不会像 channel 那样把主线程卡死
					mu.Lock()
					statusCounts[statusCode]++
					totalReq++
					mu.Unlock()
				}
			}
		}(i)
	}

	// 现在 wg.Wait() 绝对不会卡死了！
	wg.Wait()

	// 汇总压测报告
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
