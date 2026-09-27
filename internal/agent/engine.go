package agent

import (
	"context"
	"fmt"
	"sync"

	"go-service-probe/internal/llm"
	"go-service-probe/internal/logger"
	"go-service-probe/internal/tools"
)

// Engine is the core ReAct loop orchestrator
type Engine struct {
	Client        llm.LLMClient
	Tools         map[string]tools.AgentTool
	MaxIterations int
	SystemPrompt  string
}

// NewEngine initializes the agent engine with defaults
func NewEngine(client llm.LLMClient, maxIterations int) *Engine {
	return &Engine{
		Client:        client,
		Tools:         make(map[string]tools.AgentTool),
		MaxIterations: maxIterations,
		SystemPrompt:  "You are an expert SRE and QA Agent specialized in diagnosing distributed systems. Use the available tools to investigate issues, run tests, and synthesize findings into actionable reports. Always explain your reasoning before using a tool.",
	}
}

// Register adds a tool to the engine's capability set
func (e *Engine) Register(t tools.AgentTool) {
	e.Tools[t.Name()] = t
}

// Run executes the ReAct (Reason + Act) loop to fulfill a user prompt
func (e *Engine) Run(ctx context.Context, userPrompt string) (string, error) {
	log := logger.Ctx(ctx)

	messages := []llm.Message{
		{Role: "system", Content: e.SystemPrompt},
		{Role: "user", Content: userPrompt},
	}

	var toolDefs []llm.ToolDefinition
	for _, t := range e.Tools {
		toolDefs = append(toolDefs, t.ToLLMDefinition())
	}

	log.Info("agent run started",
		"tools_available", len(toolDefs),
		"max_iterations", e.MaxIterations,
	)

	var lastTextContent string // track last LLM text for graceful overflow

	for i := 0; i < e.MaxIterations; i++ {
		log.Info("calling LLM", "iteration", i+1)

		respMsg, err := e.Client.Chat(messages, toolDefs)
		if err != nil {
			return lastTextContent, fmt.Errorf("LLM API error on iteration %d: %w", i+1, err)
		}

		messages = append(messages, respMsg)

		// Track any text the LLM produced (useful if we hit max iterations)
		if respMsg.Content != "" {
			lastTextContent = respMsg.Content
		}

		// No tool calls = LLM has synthesized the final answer
		if len(respMsg.ToolCalls) == 0 {
			log.Info("agent run complete", "iterations_used", i+1)
			return respMsg.Content, nil
		}

		log.Info("executing tools", "count", len(respMsg.ToolCalls))

		// Execute tools concurrently when multiple are requested in one turn
		type toolResult struct {
			toolCallID string
			content    string
		}

		results := make([]toolResult, len(respMsg.ToolCalls))
		var wg sync.WaitGroup

		for idx, toolCall := range respMsg.ToolCalls {
			wg.Add(1)
			go func(idx int, tc llm.ToolCall) {
				defer wg.Done()

				toolName := tc.Function.Name
				argsJSON := tc.Function.Arguments

				log.Info("tool executing", "tool", toolName, "call_id", tc.ID)

				tool, exists := e.Tools[toolName]
				if !exists {
					results[idx] = toolResult{
						toolCallID: tc.ID,
						content:    fmt.Sprintf(`{"error": "tool '%s' not found"}`, toolName),
					}
					return
				}

				resultJSON, err := tool.Execute(ctx, argsJSON)
				if err != nil {
					log.Info("tool execution failed", "tool", toolName, "error", err.Error())
					resultJSON = fmt.Sprintf(`{"error": "%s"}`, err.Error())
				} else {
					log.Info("tool execution succeeded", "tool", toolName)
				}

				results[idx] = toolResult{
					toolCallID: tc.ID,
					content:    resultJSON,
				}
			}(idx, toolCall)
		}

		wg.Wait()

		// Append all tool results to message history in order
		for _, r := range results {
			messages = append(messages, llm.Message{
				Role:       "tool",
				Content:    r.content,
				ToolCallID: r.toolCallID,
			})
		}
	}

	// Graceful overflow: return last known LLM content instead of empty string
	log.Info("max iterations reached", "max", e.MaxIterations)
	if lastTextContent != "" {
		return lastTextContent, fmt.Errorf("reached max iterations (%d), returning last partial response", e.MaxIterations)
	}
	return "", fmt.Errorf("reached max iterations (%d) without producing a final answer", e.MaxIterations)
}
