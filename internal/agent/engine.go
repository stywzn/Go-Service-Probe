package agent

import (
	"context"
	"fmt"
	"go-service-probe/internal/llm"
	"go-service-probe/internal/tools"
)

// Engine is the core orchestrator for the ReAct loop
type Engine struct {
	Client llm.LLMClient
	Tools  map[string]tools.AgentTool
}

// NewEngine initializes the agent engine
func NewEngine(client llm.LLMClient) *Engine {
	return &Engine{
		Client: client,
		Tools:  make(map[string]tools.AgentTool),
	}
}

// Register adds a tool to the engine's capability list
func (e *Engine) Register(t tools.AgentTool) {
	e.Tools[t.Name()] = t
}

// Run executes the ReAct (Reason + Act) loop to fulfill a user prompt
func (e *Engine) Run(ctx context.Context, userPrompt string) (string, error) {
	messages := []llm.Message{
		{Role: "system", Content: "You are an expert SRE and QA Agent. Use tools to diagnose system issues or run tests."},
		{Role: "user", Content: userPrompt},
	}

	// Prepare tool definitions for the LLM
	var toolDefs []llm.ToolDefinition
	for _, t := range e.Tools {
		toolDefs = append(toolDefs, t.ToLLMDefinition())
	}

	const maxIterations = 5
	for i := 0; i < maxIterations; i++ {
		// 1. Call the LLM
		fmt.Printf("[Agent Engine] Calling LLM (Iteration %d)...\n", i+1)
		respMsg, err := e.Client.Chat(messages, toolDefs)
		if err != nil {
			return "", fmt.Errorf("LLM API error: %v", err)
		}

		messages = append(messages, respMsg)

		// 2. Check if the LLM decided to call a tool
		if len(respMsg.ToolCalls) == 0 {
			// No tools called, the LLM has synthesized the final answer
			return respMsg.Content, nil
		}

		// 3. Execute the requested tools
		for _, toolCall := range respMsg.ToolCalls {
			toolName := toolCall.Function.Name
			argsJSON := toolCall.Function.Arguments

			fmt.Printf("=> [Agent Exec] LLM requested tool: %s\n", toolName)

			tool, exists := e.Tools[toolName]
			if !exists {
				errMsg := fmt.Sprintf("Error: Tool '%s' not found", toolName)
				messages = append(messages, llm.Message{Role: "tool", Content: errMsg, ToolCallID: toolCall.ID})
				continue
			}

			// Run the actual Go function
			resultJSON, err := tool.Execute(ctx, argsJSON)
			if err != nil {
				resultJSON = fmt.Sprintf("Execution error: %v", err)
			}

			// 4. Append tool result back to the message history
			messages = append(messages, llm.Message{
				Role:       "tool",
				Content:    resultJSON,
				ToolCallID: toolCall.ID,
			})
		}
	}

	return "", fmt.Errorf("reached maximum ReAct iterations (%d)", maxIterations)
}
