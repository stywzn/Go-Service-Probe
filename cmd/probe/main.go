package main

import (
	"context"
	"fmt"
	"os"
	"os/signal"
	"syscall"

	"go-service-probe/internal/agent"
	"go-service-probe/internal/llm"
	"go-service-probe/internal/tools"

	"github.com/joho/godotenv"
)

func main() {
	// ==========================================
	// 1. 核心护城河：接管操作系统的 Ctrl+C 信号
	// ==========================================
	// 这里不再使用普通的 context.Background()，而是与系统中断信号绑定。
	// 一旦你在终端按下 Ctrl+C，这个 ctx 就会自动发出 Done() 信号给底层的所有协程。
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop() // 程序退出时释放监听资源

	fmt.Println("Probe Agent Starting... (Press Ctrl+C during the test to see graceful shutdown)")

	// ==========================================
	// 2. 加载配置与初始化 (原本的逻辑)
	// ==========================================
	_ = godotenv.Load()
	apiKey := os.Getenv("LLM_API_KEY")
	baseURL := os.Getenv("LLM_BASE_URL")
	model := os.Getenv("LLM_MODEL")

	if apiKey == "" {
		fmt.Println("Error: LLM_API_KEY is not set in .env or system environment.")
		return
	}

	client := llm.NewRealClient(apiKey, baseURL, model)
	engine := agent.NewEngine(client)
	engine.Register(&tools.HTTPStressTool{})

	// ==========================================
	// 3. 定义任务 (注意：我把时间改成了 60 秒)
	// ==========================================
	// 改成 60 秒是为了让压测工具跑得久一点，给你留出手动按 Ctrl+C 的时间。
	userPrompt := "Please stress test http://localhost:8080. Use 100 concurrency for 60 seconds. After the test, analyze the result and tell me if the service is stable."

	fmt.Println("======================================================")
	fmt.Printf("[User Input]: %s\n", userPrompt)
	fmt.Println("======================================================")

	// ==========================================
	// 4. 运行 Agent (传入带有信号监听的 ctx)
	// ==========================================
	finalResponse, err := engine.Run(ctx, userPrompt)
	if err != nil {
		fmt.Printf("\n[System] Agent execution stopped or failed: %v\n", err)
		return
	}

	fmt.Println("\n================ FINAL AGENT RESPONSE ================")
	fmt.Println(finalResponse)
	fmt.Println("======================================================")
}
