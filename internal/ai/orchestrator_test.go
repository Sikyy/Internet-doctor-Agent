package ai

import (
	"context"
	"log/slog"
	"testing"

	"github.com/Sikyy/Internet-doctor-Agent/internal/ai/llm"
	"github.com/Sikyy/Internet-doctor-Agent/internal/eventbus"
	"github.com/Sikyy/Internet-doctor-Agent/internal/storage"
)

type testProvider struct {
	response *llm.Response
}

func (t *testProvider) Chat(ctx context.Context, msgs []llm.Message, tools []llm.ToolDef) (*llm.Response, error) {
	return t.response, nil
}
func (t *testProvider) Name() string { return "test" }

func TestOrchestrator_HighConfidence(t *testing.T) {
	db, err := storage.NewDB(t.TempDir() + "/test.db")
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	bus := eventbus.New()

	provider := &testProvider{
		response: &llm.Response{
			Content: `{"root_cause":"DNS pollution","confidence":"high","explanation":"Your DNS is being polluted by the ISP","actions":[],"excluded":["speed","routing"],"next_steps":[]}`,
		},
	}

	orch := NewOrchestrator(
		provider,
		NewContextBuilder(db),
		NewToolRegistry(nil),
		bus,
		db,
		5,
		slog.Default(),
	)

	output, err := orch.Diagnose(context.Background(), "dns.anomaly")
	if err != nil {
		t.Fatalf("Diagnose failed: %v", err)
	}
	if output.Confidence != ConfidenceHigh {
		t.Errorf("expected high confidence, got %s", output.Confidence)
	}
	if output.RootCause != "DNS pollution" {
		t.Errorf("expected root cause DNS pollution, got %s", output.RootCause)
	}
	if !output.ShouldAutoExecute() {
		t.Error("high confidence should auto-execute")
	}
}
