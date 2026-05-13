package ai

import (
	"context"
	"encoding/json"
	"fmt"
	"log/slog"
	"sync"
	"time"
	"github.com/Sikyy/Internet-doctor-Agent/internal/ai/llm"
	"github.com/Sikyy/Internet-doctor-Agent/internal/eventbus"
	"github.com/Sikyy/Internet-doctor-Agent/internal/storage"
)

type Orchestrator struct {
	mu             sync.RWMutex
	provider       llm.Provider
	contextBuilder *ContextBuilder
	toolRegistry   *ToolRegistry
	bus            *eventbus.Bus
	db             *storage.DB
	maxRounds      int
	logger         *slog.Logger
}

func NewOrchestrator(
	provider llm.Provider,
	cb *ContextBuilder,
	tr *ToolRegistry,
	bus *eventbus.Bus,
	db *storage.DB,
	maxRounds int,
	logger *slog.Logger,
) *Orchestrator {
	if logger == nil {
		logger = slog.Default()
	}
	return &Orchestrator{
		provider:       provider,
		contextBuilder: cb,
		toolRegistry:   tr,
		bus:            bus,
		db:             db,
		maxRounds:      maxRounds,
		logger:         logger,
	}
}

func (o *Orchestrator) SetProvider(p llm.Provider) {
	o.mu.Lock()
	defer o.mu.Unlock()
	o.provider = p
}

func (o *Orchestrator) getProvider() llm.Provider {
	o.mu.RLock()
	defer o.mu.RUnlock()
	return o.provider
}

const systemPrompt = `You are Internet Doctor, a home network diagnostic AI.
You analyze network metrics and diagnose issues. Always respond with valid JSON:
{
  "root_cause": "brief description of the root cause",
  "confidence": "high|medium|low",
  "explanation": "user-friendly explanation in the user's language",
  "actions": [{"tool_name": "...", "params": {...}, "description": "...", "risk_level": "low|high"}],
  "excluded": ["things you ruled out"],
  "next_steps": ["if confidence is low, what else to check"]
}
Rules:
- Set confidence=high only when data clearly supports the conclusion
- Set confidence=low when you cannot determine the root cause
- Never guess — if unsure, say so and suggest what data would help
- All explanations should be in the same language as the user's context`

func (o *Orchestrator) Diagnose(ctx context.Context, triggerEvent string) (*DiagnosisOutput, error) {
	diagCtx, err := o.contextBuilder.Build(triggerEvent)
	if err != nil {
		return nil, fmt.Errorf("build context: %w", err)
	}

	messages := []llm.Message{
		{Role: "system", Content: systemPrompt},
		{Role: "user", Content: fmt.Sprintf("Diagnose this network issue:\n%s", diagCtx.ToJSON())},
	}

	tools := o.toolRegistry.GetToolDefs()
	var finalOutput *DiagnosisOutput

	for round := 0; round < o.maxRounds; round++ {
		o.logger.Info("ReAct round", "round", round+1, "trigger", triggerEvent)

		resp, err := o.getProvider().Chat(ctx, messages, tools)
		if err != nil {
			return nil, fmt.Errorf("LLM call failed: %w", err)
		}

		if len(resp.ToolCalls) > 0 {
			messages = append(messages, llm.Message{Role: "assistant", Content: resp.Content})
			for _, tc := range resp.ToolCalls {
				result, err := o.toolRegistry.Execute(ctx, tc)
				if err != nil {
					result = fmt.Sprintf(`{"error": %q}`, err.Error())
				}
				messages = append(messages, llm.Message{
					Role:    "user",
					Content: fmt.Sprintf("Tool %s result: %s", tc.Name, result),
				})
			}
			continue
		}

		output, err := ParseDiagnosisOutput(resp.Content)
		if err != nil {
			o.logger.Warn("failed to parse diagnosis output", "error", err)
			output = &DiagnosisOutput{Confidence: ConfidenceLow, Explanation: resp.Content}
		}
		finalOutput = output
		break
	}

	if finalOutput == nil {
		finalOutput = &DiagnosisOutput{
			Confidence:  ConfidenceLow,
			Explanation: "Reached maximum diagnosis rounds without conclusion.",
			NextSteps:   []string{"Try manual diagnosis or contact ISP"},
		}
	}

	contextJSON, _ := json.Marshal(diagCtx)
	outputJSON, _ := json.Marshal(finalOutput)
	o.db.InsertDiagnosis(&storage.DiagnosisRecord{
		TriggerEvent: triggerEvent,
		Context:      string(contextJSON),
		AIResponse:   string(outputJSON),
		Confidence:   string(finalOutput.Confidence),
		ActionsJSON:  "[]",
		Timestamp:    time.Now(),
	})

	o.bus.Publish(eventbus.Event{
		Type:   "diagnosis.result",
		Source: "ai-orchestrator",
		Payload: map[string]any{
			"confidence":  finalOutput.Confidence,
			"root_cause":  finalOutput.RootCause,
			"explanation": finalOutput.Explanation,
		},
	})

	return finalOutput, nil
}

func (o *Orchestrator) Chat(ctx context.Context, userMessage string) (*DiagnosisOutput, error) {
	return o.Diagnose(ctx, "user_chat: "+userMessage)
}
