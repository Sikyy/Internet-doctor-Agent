package llm

import (
	"context"
	"testing"
)

type mockProvider struct {
	response *Response
	err      error
}

func (m *mockProvider) Chat(ctx context.Context, msgs []Message, tools []ToolDef) (*Response, error) {
	return m.response, m.err
}
func (m *mockProvider) Name() string { return "mock" }

func TestProviderInterface(t *testing.T) {
	mock := &mockProvider{
		response: &Response{Content: "DNS is the issue", TokensUsed: 100},
	}
	var p Provider = mock
	resp, err := p.Chat(context.Background(), []Message{{Role: "user", Content: "test"}}, nil)
	if err != nil {
		t.Fatal(err)
	}
	if resp.Content != "DNS is the issue" {
		t.Errorf("unexpected content: %s", resp.Content)
	}
}
