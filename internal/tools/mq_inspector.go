package tools

import (
	"context"
	"encoding/json"
	"fmt"

	"go-service-probe/internal/llm"
)

// MQInspectorArgs defines the JSON structure expected from the LLM
type MQInspectorArgs struct {
	QueueName string `json:"queue_name"`
}

// MQInspectorTool implements the AgentTool interface
type MQInspectorTool struct{}

func (t *MQInspectorTool) Name() string {
	return "check_mq_backlog"
}

func (t *MQInspectorTool) Description() string {
	return "Check the number of unacknowledged or queued messages in a specific RabbitMQ queue."
}

// GetParameters returns the JSON schema for LLM input validation
func (t *MQInspectorTool) GetParameters() any {
	return map[string]any{
		"type": "object",
		"properties": map[string]any{
			"queue_name": map[string]any{"type": "string", "description": "The RabbitMQ queue name to inspect"},
		},
		"required": []string{"queue_name"},
	}
}

// ToLLMDefinition converts the tool metadata into the standard LLM API format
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

// Execute performs the actual inspection (Mocked for now)
func (t *MQInspectorTool) Execute(ctx context.Context, argsJSON string) (string, error) {
	var args MQInspectorArgs
	if err := json.Unmarshal([]byte(argsJSON), &args); err != nil {
		return "", fmt.Errorf("argument parsing failed: %v", err)
	}

	fmt.Printf("[MQInspectorTool] Inspecting RabbitMQ queue: %s\n", args.QueueName)

	// Simulated response
	result := map[string]any{
		"queue":                   args.QueueName,
		"messages_ready":          0,
		"messages_unacknowledged": 0,
		"status":                  "healthy",
	}

	respBytes, _ := json.Marshal(result)
	return string(respBytes), nil
}
