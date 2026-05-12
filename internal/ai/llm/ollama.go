package llm

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
)

type OllamaProvider struct {
	baseURL string
	model   string
	client  *http.Client
}

func NewOllama(baseURL, model string) *OllamaProvider {
	if model == "" {
		model = "llama3.1:8b"
	}
	return &OllamaProvider{baseURL: baseURL, model: model, client: &http.Client{}}
}

func (o *OllamaProvider) Name() string { return "ollama" }

func (o *OllamaProvider) Chat(ctx context.Context, messages []Message, tools []ToolDef) (*Response, error) {
	body := map[string]any{
		"model":    o.model,
		"messages": messages,
		"stream":   false,
	}
	if len(tools) > 0 {
		body["tools"] = convertToolsForOllama(tools)
	}

	payload, _ := json.Marshal(body)
	req, err := http.NewRequestWithContext(ctx, "POST", o.baseURL+"/api/chat", bytes.NewReader(payload))
	if err != nil {
		return nil, err
	}
	req.Header.Set("Content-Type", "application/json")

	resp, err := o.client.Do(req)
	if err != nil {
		return nil, fmt.Errorf("ollama request failed: %w", err)
	}
	defer resp.Body.Close()

	data, _ := io.ReadAll(resp.Body)
	if resp.StatusCode != 200 {
		return nil, fmt.Errorf("ollama error %d: %s", resp.StatusCode, data)
	}

	var result struct {
		Message struct {
			Content   string `json:"content"`
			ToolCalls []struct {
				Function struct {
					Name      string          `json:"name"`
					Arguments json.RawMessage `json:"arguments"`
				} `json:"function"`
			} `json:"tool_calls"`
		} `json:"message"`
		EvalCount int `json:"eval_count"`
	}
	if err := json.Unmarshal(data, &result); err != nil {
		return nil, err
	}

	response := &Response{
		Content:    result.Message.Content,
		TokensUsed: result.EvalCount,
	}
	for _, tc := range result.Message.ToolCalls {
		response.ToolCalls = append(response.ToolCalls, ToolCall{
			Name: tc.Function.Name,
			Args: string(tc.Function.Arguments),
		})
	}
	return response, nil
}

func convertToolsForOllama(tools []ToolDef) []map[string]any {
	var result []map[string]any
	for _, t := range tools {
		tool := map[string]any{
			"type": "function",
			"function": map[string]any{
				"name":        t.Name,
				"description": t.Description,
				"parameters":  json.RawMessage(t.ParamsSchema),
			},
		}
		result = append(result, tool)
	}
	return result
}
