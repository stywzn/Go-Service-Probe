package main

import (
	"context"
	"fmt"
	"os"

	"go-service-probe/internal/agent"
	"go-service-probe/internal/llm"
	"go-service-probe/internal/tools"

	"github.com/joho/godotenv"
)

func main() {
	// 1. Load .env file.
	// We ignore the error because in production (Docker/K8s),
	// the .env file won't exist, and env vars will be injected by the system.
	_ = godotenv.Load()

	// 2. Read configs from environment variables
	apiKey := os.Getenv("LLM_API_KEY")
	baseURL := os.Getenv("LLM_BASE_URL")
	model := os.Getenv("LLM_MODEL")

	if apiKey == "" {
		fmt.Println("Error: LLM_API_KEY is not set in .env or system environment.")
		return
	}

	// 3. Initialize the Real LLM Client
	client := llm.NewRealClient(apiKey, baseURL, model)

	// 4. Initialize the ReAct Agent Engine
	engine := agent.NewEngine(client)

	// 5. Register SRE tools
	engine.Register(&tools.HTTPStressTool{})
	// engine.Register(&tools.MQInspectorTool{})

	// 6. Define the user prompt
	userPrompt := "Please stress test http://localhost:8080. Use 100 concurrency for 2 seconds. After the test, analyze the result and tell me if the service is stable."

	fmt.Println("======================================================")
	fmt.Printf("[User Input]: %s\n", userPrompt)
	fmt.Println("======================================================")

	// 7. Run the Agent loop
	ctx := context.Background()
	finalResponse, err := engine.Run(ctx, userPrompt)
	if err != nil {
		fmt.Printf("\nAgent execution failed: %v\n", err)
		return
	}

	// 8. Output the final result
	fmt.Println("\n================ FINAL AGENT RESPONSE ================")
	fmt.Println(finalResponse)
	fmt.Println("======================================================")
}
