package config

import (
	"fmt"
	"os"
	"strconv"
)

// Mode defines how the agent runs
type Mode string

const (
	ModeCLI    Mode = "cli"
	ModeServer Mode = "server"
)

// Config holds all application configuration
type Config struct {
	Mode          Mode
	LLMAPIKey     string
	LLMBaseURL    string
	LLMModel      string
	RabbitMQURL   string
	PrometheusURL string
	MaxIterations int
	ServerAddr    string
	ServerTimeout int // request timeout in seconds
}

func Load() (*Config, error) {
	cfg := &Config{
		Mode:          Mode(getEnvOrDefault("PROBE_MODE", "cli")),
		LLMAPIKey:     os.Getenv("LLM_API_KEY"),
		LLMBaseURL:    getEnvOrDefault("LLM_BASE_URL", "https://api.openai.com/v1/chat/completions"),
		LLMModel:      getEnvOrDefault("LLM_MODEL", "gpt-4o-mini"),
		RabbitMQURL:   getEnvOrDefault("RABBITMQ_URL", "amqp://guest:guest@localhost:5672/"),
		PrometheusURL: getEnvOrDefault("PROMETHEUS_URL", "http://localhost:9090"),
		MaxIterations: getEnvAsIntOrDefault("AGENT_MAX_ITERATIONS", 10),
		ServerAddr:    getEnvOrDefault("SERVER_ADDR", ":8090"),
		ServerTimeout: getEnvAsIntOrDefault("SERVER_TIMEOUT_SEC", 300),
	}
	return cfg, cfg.validate()
}

func (c *Config) validate() error {
	if c.LLMAPIKey == "" {
		return fmt.Errorf("LLM_API_KEY is required but not set")
	}
	if c.MaxIterations <= 0 || c.MaxIterations > 50 {
		return fmt.Errorf("AGENT_MAX_ITERATIONS must be between 1 and 50, got %d", c.MaxIterations)
	}
	if c.Mode != ModeCLI && c.Mode != ModeServer {
		return fmt.Errorf("PROBE_MODE must be 'cli' or 'server', got '%s'", c.Mode)
	}
	return nil
}

func getEnvOrDefault(key, defaultVal string) string {
	if v := os.Getenv(key); v != "" {
		return v
	}
	return defaultVal
}

func getEnvAsIntOrDefault(key string, defaultVal int) int {
	if v := os.Getenv(key); v != "" {
		if n, err := strconv.Atoi(v); err == nil {
			return n
		}
	}
	return defaultVal
}
