package llm

import (
	"fmt"
)

// MockClient implements LLMClient for local testing without an API key
type MockClient struct{}

// Chat simulates the LLM's reasoning process based on the conversation history length
func (m *MockClient) Chat(messages []Message, tools []ToolDefinition) (Message, error) {
	// If length is 2, it's the first turn: The LLM decides to call the stress test tool.
	if len(messages) == 2 {
		fmt.Println("   -> [Mock LLM] Analyzing user prompt and deciding to call 'http_stress_tester'...")
		return Message{
			Role: "assistant",
			ToolCalls: []ToolCall{
				{
					ID:   "call_mock_12345",
					Type: "function",
					Function: FunctionCall{
						Name:      "http_stress_tester",
						Arguments: `{"target_url": "http://localhost:8080", "method": "GET", "concurrency": 50, "duration_sec": 3}`,
					},
				},
			},
		}, nil
	}

	// If length > 2, the LLM reads the tool result and generates a final human-readable summary.
	fmt.Println("   -> [Mock LLM] Analyzing tool execution results to generate final report...")
	lastMsg := messages[len(messages)-1]

	finalSummary := fmt.Sprintf(
		"Here is the diagnostic report based on the stress test:\n\nRaw Data:\n%s\n\nAnalysis: The tool successfully executed the load test. Please check the 'status_breakdown' to see if there were any 500 errors or rate limits (429) hit during the test.",
		lastMsg.Content,
	)

	return Message{
		Role:    "assistant",
		Content: finalSummary,
	}, nil
}
