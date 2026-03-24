package llm

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"time"
)

// OpenAIReq represents the standard request body for OpenAI-compatible APIs
type OpenAIReq struct {
	Model    string           `json:"model"`
	Messages []Message        `json:"messages"`
	Tools    []ToolDefinition `json:"tools,omitempty"`
}

// OpenAIResp represents the standard response body
type OpenAIResp struct {
	Choices []struct {
		Message Message `json:"message"`
	} `json:"choices"`
}

// RealClient implements LLMClient using standard HTTP requests
type RealClient struct {
	APIKey  string
	BaseURL string
	Model   string
}

// NewRealClient initializes a new real LLM client
func NewRealClient(apiKey, baseURL, model string) *RealClient {
	return &RealClient{
		APIKey:  apiKey,
		BaseURL: baseURL,
		Model:   model,
	}
}

// Chat sends the conversation and available tools to the LLM API
func (c *RealClient) Chat(messages []Message, tools []ToolDefinition) (Message, error) {
	reqBody := OpenAIReq{
		Model:    c.Model,
		Messages: messages,
		Tools:    tools,
	}

	jsonData, err := json.Marshal(reqBody)
	if err != nil {
		return Message{}, fmt.Errorf("failed to marshal request: %v", err)
	}

	req, err := http.NewRequest("POST", c.BaseURL, bytes.NewBuffer(jsonData))
	if err != nil {
		return Message{}, fmt.Errorf("failed to create request: %v", err)
	}

	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Authorization", "Bearer "+c.APIKey)

	client := &http.Client{Timeout: 60 * time.Second}
	resp, err := client.Do(req)
	if err != nil {
		return Message{}, fmt.Errorf("HTTP request failed: %v", err)
	}
	defer resp.Body.Close()

	bodyBytes, _ := io.ReadAll(resp.Body)

	if resp.StatusCode != 200 {
		return Message{}, fmt.Errorf("API error (status %d): %s", resp.StatusCode, string(bodyBytes))
	}

	var apiResp OpenAIResp
	if err := json.Unmarshal(bodyBytes, &apiResp); err != nil {
		return Message{}, fmt.Errorf("failed to parse response: %v", err)
	}

	if len(apiResp.Choices) == 0 {
		return Message{}, fmt.Errorf("empty choices in API response")
	}

	return apiResp.Choices[0].Message, nil
}
