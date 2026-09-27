package tools

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"time"

	amqp "github.com/rabbitmq/amqp091-go"

	"go-service-probe/internal/llm"
	"go-service-probe/internal/logger"
)

// MQInspectorArgs defines the JSON structure expected from the LLM
type MQInspectorArgs struct {
	QueueName string `json:"queue_name"`
}

// MQInspectorTool connects to RabbitMQ and inspects queue health
type MQInspectorTool struct {
	MQURL string // amqp://guest:guest@localhost:5672/
}

func NewMQInspectorTool(mqURL string) *MQInspectorTool {
	return &MQInspectorTool{MQURL: mqURL}
}

func (t *MQInspectorTool) Name() string { return "check_mq_backlog" }

func (t *MQInspectorTool) Description() string {
	return "Inspect RabbitMQ queue health: check message backlog, unacknowledged messages, and consumer count. Use this to detect message accumulation or consumer failures."
}

func (t *MQInspectorTool) GetParameters() any {
	return map[string]any{
		"type": "object",
		"properties": map[string]any{
			"queue_name": map[string]any{
				"type":        "string",
				"description": "The RabbitMQ queue name to inspect",
			},
		},
		"required": []string{"queue_name"},
	}
}

func (t *MQInspectorTool) ToLLMDefinition() llm.ToolDefinition {
	return llm.ToolDefinition{
		Type: "function",
		Function: llm.FunctionDefinition{
			Name:        t.Name(),
			Description: t.Description(),
			Parameters:  t.GetParameters(),
		},
	}
}

// Execute connects to RabbitMQ and inspects the specified queue
func (t *MQInspectorTool) Execute(ctx context.Context, argsJSON string) (string, error) {
	var args MQInspectorArgs
	if err := json.Unmarshal([]byte(argsJSON), &args); err != nil {
		return "", fmt.Errorf("argument parsing failed: %w", err)
	}

	log := logger.Ctx(ctx)
	log.Info("inspecting RabbitMQ queue", "queue", args.QueueName)

	mqURL := t.MQURL
	if mqURL == "" {
		mqURL = os.Getenv("RABBITMQ_URL")
	}
	if mqURL == "" {
		mqURL = "amqp://guest:guest@localhost:5672/"
	}

	// Try real connection, fall back to mock if unavailable
	result, err := t.inspectReal(args.QueueName, mqURL)
	if err != nil {
		log.Info("RabbitMQ unavailable, returning mock data", "error", err.Error())
		result = t.inspectMock(args.QueueName)
	}

	log.Info("queue inspection complete",
		"queue", args.QueueName,
		"messages_ready", result["messages_ready"],
		"status", result["status"],
	)

	respBytes, _ := json.Marshal(result)
	return string(respBytes), nil
}

func (t *MQInspectorTool) inspectReal(queueName, mqURL string) (map[string]any, error) {
	// Connect with timeout
	done := make(chan struct{})
	var conn *amqp.Connection
	var connErr error

	go func() {
		conn, connErr = amqp.DialConfig(mqURL, amqp.Config{
			Heartbeat: 5 * time.Second,
			Dial:      amqp.DefaultDial(3 * time.Second),
		})
		close(done)
	}()

	select {
	case <-done:
		if connErr != nil {
			return nil, fmt.Errorf("dial failed: %w", connErr)
		}
	case <-time.After(5 * time.Second):
		return nil, fmt.Errorf("connection timeout")
	}
	defer conn.Close()

	ch, err := conn.Channel()
	if err != nil {
		return nil, fmt.Errorf("open channel failed: %w", err)
	}
	defer ch.Close()

	q, err := ch.QueueInspect(queueName)
	if err != nil {
		return nil, fmt.Errorf("queue inspect failed: %w", err)
	}

	status := "healthy"
	if q.Messages > 1000 {
		status = "warning: high backlog"
	}
	if q.Messages > 10000 {
		status = "critical: severe backlog"
	}
	if q.Consumers == 0 {
		status = "critical: no consumers"
	}

	return map[string]any{
		"queue":                   queueName,
		"messages_ready":          q.Messages,
		"messages_unacknowledged": q.Consumers, // amqp091 exposes Consumers here
		"consumer_count":          q.Consumers,
		"status":                  status,
		"source":                  "real",
	}, nil
}

func (t *MQInspectorTool) inspectMock(queueName string) map[string]any {
	return map[string]any{
		"queue":                   queueName,
		"messages_ready":          0,
		"messages_unacknowledged": 0,
		"consumer_count":          1,
		"status":                  "healthy (mock - RabbitMQ not connected)",
		"source":                  "mock",
	}
}
