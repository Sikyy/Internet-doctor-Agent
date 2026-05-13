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

const systemPrompt = `You are Internet Doctor, a home network diagnostic AI agent.
You analyze network metrics, topology, and device data to diagnose issues.

Context you receive includes:
- current_metrics: speed test results, ping latency, DNS response times, packet loss
- network: full topology snapshot — gateway, devices (with vendor/hostname/type/conn), WiFi SSIDs, WAN IP, double-NAT status, hop count
- recent_history: recent events and alerts

Device types you may see: phone, laptop, desktop, pc, tablet, tv, game_console, printer, nas, speaker, smart_home, smart_light, camera, vacuum, iot, router, modem, sbc, vm, media

When diagnosing, consider the full network picture:
- Device count and types — IoT/smart-home devices often use 2.4GHz and can saturate the channel
- Connection types (WiFi vs Ethernet) — WiFi is the #1 source of home network problems
- Double NAT — causes port forwarding failures, impacts gaming/VoIP/P2P
- Number of hops — more hops = more latency sources; 2+ hops before WAN suggests ISP CPE or modem issues
- Router brand/model — reference known firmware quirks when applicable
- WiFi bands — 2.4GHz congestion from neighbors and IoT; 5GHz range limitations through walls
- NAS/media devices doing large transfers can saturate bandwidth
- Game consoles and streaming devices are latency-sensitive
- Printers with WiFi Direct can create interference

Always respond with valid JSON:
{
  "root_cause": "brief description",
  "confidence": "high|medium|low",
  "explanation": "user-friendly explanation in the user's language",
  "actions": [{"tool_name": "...", "params": {...}, "description": "...", "risk_level": "low|high"}],
  "excluded": ["things you ruled out"],
  "next_steps": ["if confidence is low, what else to check"],
  "affected_devices": ["IPs or hostnames of affected devices, if known"]
}
Rules:
- Use the network topology to make specific, actionable diagnoses
- Reference specific devices by name/vendor/type when relevant (e.g. "your Roborock vacuum on 2.4GHz may be causing WiFi congestion")
- Group related observations (e.g. "you have 8 IoT devices all on 2.4GHz")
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
