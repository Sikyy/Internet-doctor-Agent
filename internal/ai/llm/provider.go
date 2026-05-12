package llm

import "context"

type Message struct {
	Role    string `json:"role"`
	Content string `json:"content"`
}

type ToolCall struct {
	Name string `json:"name"`
	Args string `json:"args"`
}

type Response struct {
	Content    string     `json:"content"`
	ToolCalls  []ToolCall `json:"tool_calls,omitempty"`
	TokensUsed int        `json:"tokens_used"`
}

type ToolDef struct {
	Name         string `json:"name"`
	Description  string `json:"description"`
	ParamsSchema string `json:"params_schema"`
}

type Provider interface {
	Chat(ctx context.Context, messages []Message, tools []ToolDef) (*Response, error)
	Name() string
}
