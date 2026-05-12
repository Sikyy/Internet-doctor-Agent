package llm

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
)

type ClaudeProvider struct {
	apiKey  string
	model   string
	baseURL string
	client  *http.Client
}

func NewClaude(apiKey, model string) *ClaudeProvider {
	return NewClaudeWithBase(apiKey, model, "https://api.anthropic.com")
}

func NewClaudeWithBase(apiKey, model, baseURL string) *ClaudeProvider {
	if model == "" {
		model = "claude-sonnet-4-6-20250514"
	}
	if baseURL == "" {
		baseURL = "https://api.anthropic.com"
	}
	return &ClaudeProvider{apiKey: apiKey, model: model, baseURL: baseURL, client: &http.Client{}}
}

func (c *ClaudeProvider) Name() string { return "claude" }

func (c *ClaudeProvider) Chat(ctx context.Context, messages []Message, tools []ToolDef) (*Response, error) {
	var systemPrompt string
	var apiMessages []map[string]string
	for _, m := range messages {
		if m.Role == "system" {
			systemPrompt = m.Content
			continue
		}
		apiMessages = append(apiMessages, map[string]string{"role": m.Role, "content": m.Content})
	}

	body := map[string]any{
		"model":      c.model,
		"max_tokens": 4096,
		"messages":   apiMessages,
	}
	if systemPrompt != "" {
		body["system"] = systemPrompt
	}
	if len(tools) > 0 {
		body["tools"] = convertToolsForClaude(tools)
	}

	payload, _ := json.Marshal(body)
	req, err := http.NewRequestWithContext(ctx, "POST", c.baseURL+"/v1/messages", bytes.NewReader(payload))
	if err != nil {
		return nil, err
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("x-api-key", c.apiKey)
	req.Header.Set("anthropic-version", "2023-06-01")

	resp, err := c.client.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()

	data, _ := io.ReadAll(resp.Body)
	if resp.StatusCode != 200 {
		return nil, fmt.Errorf("claude error %d: %s", resp.StatusCode, data)
	}

	var result struct {
		Content []struct {
			Type  string          `json:"type"`
			Text  string          `json:"text"`
			Name  string          `json:"name"`
			Input json.RawMessage `json:"input"`
		} `json:"content"`
		Usage struct {
			InputTokens  int `json:"input_tokens"`
			OutputTokens int `json:"output_tokens"`
		} `json:"usage"`
	}
	if err := json.Unmarshal(data, &result); err != nil {
		return nil, err
	}

	response := &Response{
		TokensUsed: result.Usage.InputTokens + result.Usage.OutputTokens,
	}
	for _, block := range result.Content {
		switch block.Type {
		case "text":
			response.Content += block.Text
		case "tool_use":
			response.ToolCalls = append(response.ToolCalls, ToolCall{
				Name: block.Name,
				Args: string(block.Input),
			})
		}
	}
	return response, nil
}

func convertToolsForClaude(tools []ToolDef) []map[string]any {
	var result []map[string]any
	for _, t := range tools {
		tool := map[string]any{
			"name":         t.Name,
			"description":  t.Description,
			"input_schema": json.RawMessage(t.ParamsSchema),
		}
		result = append(result, tool)
	}
	return result
}
