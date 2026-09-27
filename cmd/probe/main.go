package main

import (
	"bufio"
	"context"
	"fmt"
	"os"
	"os/signal"
	"strings"
	"syscall"

	"github.com/joho/godotenv"

	"go-service-probe/internal/agent"
	"go-service-probe/internal/config"
	"go-service-probe/internal/llm"
	"go-service-probe/internal/logger"
	"go-service-probe/internal/server"
	"go-service-probe/internal/tools"
)

func main() {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	logger.Setup()
	ctx = logger.WithTraceID(ctx)
	log := logger.Ctx(ctx)

	_ = godotenv.Load()

	cfg, err := config.Load()
	if err != nil {
		log.Error("config load failed", "error", err)
		fmt.Fprintf(os.Stderr, "\nError: %v\n\nRequired:\n  LLM_API_KEY=<key>\n\nOptional:\n  PROBE_MODE=cli|server  (default: cli)\n  LLM_BASE_URL           (default: https://api.openai.com/v1/chat/completions)\n  LLM_MODEL              (default: gpt-4o-mini)\n  RABBITMQ_URL           (default: amqp://guest:guest@localhost:5672/)\n  PROMETHEUS_URL         (default: http://localhost:9090)\n  SERVER_ADDR            (default: :8090)\n  SERVER_TIMEOUT_SEC     (default: 300)\n  AGENT_MAX_ITERATIONS   (default: 10)\n  USE_MOCK=true          (skip API key for local testing)\n", err)
		os.Exit(1)
	}

	// Build LLM client
	var client llm.LLMClient
	if os.Getenv("USE_MOCK") == "true" {
		client = &llm.MockClient{}
		log.Info("using mock LLM client")
	} else {
		client = llm.NewRealClient(cfg.LLMAPIKey, cfg.LLMBaseURL, cfg.LLMModel)
	}

	// Build engine with all tools
	engine := agent.NewEngine(client, cfg.MaxIterations)
	engine.Register(&tools.HTTPStressTool{})
	engine.Register(tools.NewMQInspectorTool(cfg.RabbitMQURL))
	engine.Register(tools.NewPrometheusQueryTool(cfg.PrometheusURL))

	switch cfg.Mode {
	case config.ModeServer:
		runServer(ctx, engine, cfg)
	default:
		runCLI(ctx, engine, cfg)
	}
}

// runServer starts the HTTP API server
func runServer(ctx context.Context, engine *agent.Engine, cfg *config.Config) {
	log := logger.Ctx(ctx)
	log.Info("starting in server mode", "addr", cfg.ServerAddr)

	printServerBanner(cfg)

	srv := server.New(engine, cfg)
	if err := srv.Start(ctx); err != nil {
		log.Error("server stopped", "error", err)
	}
}

// runCLI starts the interactive command-line interface
func runCLI(ctx context.Context, engine *agent.Engine, cfg *config.Config) {
	printCLIBanner(cfg)
	scanner := bufio.NewScanner(os.Stdin)

	for {
		fmt.Print("\n🔍 Probe> ")

		select {
		case <-ctx.Done():
			fmt.Println("\n[Agent] Shutting down gracefully...")
			return
		default:
		}

		if !scanner.Scan() {
			break
		}

		input := strings.TrimSpace(scanner.Text())
		switch input {
		case "":
			continue
		case "exit", "quit":
			fmt.Println("[Agent] Goodbye.")
			return
		case "help":
			printHelp()
			continue
		}

		reqCtx := logger.WithTraceID(ctx)
		fmt.Println("\n[Agent] Running... (Ctrl+C to interrupt)")
		fmt.Println(strings.Repeat("─", 60))

		response, err := engine.Run(reqCtx, input)
		if err != nil {
			fmt.Printf("\n⚠️  [Agent Error]: %v\n", err)
			if response != "" {
				fmt.Printf("\n[Partial Response]:\n%s\n", response)
			}
			continue
		}

		fmt.Println(strings.Repeat("─", 60))
		fmt.Printf("\n✅ [Agent Response]:\n\n%s\n", response)
	}
}

func printCLIBanner(cfg *config.Config) {
	fmt.Println(`
╔═══════════════════════════════════════════════════════════╗
║           Go Service Probe — AIOps Agent (CLI)            ║
╚═══════════════════════════════════════════════════════════╝`)
	printConfig(cfg)
	fmt.Println(`  Commands: help | exit`)
}

func printServerBanner(cfg *config.Config) {
	fmt.Println(`
╔═══════════════════════════════════════════════════════════╗
║         Go Service Probe — AIOps Agent (Server)           ║
╚═══════════════════════════════════════════════════════════╝`)
	printConfig(cfg)
	fmt.Printf("  Listening: http://localhost%s\n\n", cfg.ServerAddr)
	fmt.Printf("  Endpoints:\n")
	fmt.Printf("    GET  /health  — liveness probe\n")
	fmt.Printf("    GET  /tools   — list available tools\n")
	fmt.Printf("    POST /run     — run agent  {\"prompt\": \"...\"}\n\n")
	fmt.Printf("  Example:\n")
	fmt.Printf("    curl -X POST http://localhost%s/run \\\n", cfg.ServerAddr)
	fmt.Printf("      -H 'Content-Type: application/json' \\\n")
	fmt.Printf("      -d '{\"prompt\":\"stress test http://localhost:8080 with 50 concurrency for 10s\"}'\n\n")
}

func printConfig(cfg *config.Config) {
	fmt.Printf("\n  Model:      %s\n", cfg.LLMModel)
	fmt.Printf("  Prometheus: %s\n", cfg.PrometheusURL)
	fmt.Printf("  RabbitMQ:   %s\n", cfg.RabbitMQURL)
	fmt.Printf("  Max Iters:  %d\n\n", cfg.MaxIterations)
	fmt.Println("  Tools:")
	fmt.Println("    • http_stress_tester  — load test HTTP endpoints")
	fmt.Println("    • check_mq_backlog    — inspect RabbitMQ queues")
	fmt.Println("    • query_prometheus    — PromQL metric queries")
	fmt.Println()
}

func printHelp() {
	fmt.Println(`
Example prompts:
  "Stress test http://localhost:8080/health with 50 concurrency for 30s"
  "Check if the orders queue has any backlog"
  "Query Prometheus for gateway error rate"
  "Gateway is returning 500 errors, diagnose the issue"
  "Check QPS and error rate, then verify rate limiting is working"
`)
}
