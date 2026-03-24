package tools

import (
	"context"
	"go-service-probe/internal/llm"
)

// AgentTool is the standard interface every infrastructure tool must implement
type AgentTool interface {
	Name() string
	Description() string
	// GetParameters returns the JSON Schema defining the tool's inputs
	GetParameters() any
	// Execute runs the actual Go code based on the LLM's JSON arguments
	Execute(ctx context.Context, argsJSON string) (string, error)
	// ToLLMDefinition converts the tool into a format the LLM API understands
	ToLLMDefinition() llm.ToolDefinition
}
