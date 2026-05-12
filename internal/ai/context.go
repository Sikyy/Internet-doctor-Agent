package ai

import (
	"encoding/json"
	"fmt"
	"time"
	"github.com/Sikyy/Internet-doctor-Agent/internal/storage"
)

type DiagnosisContext struct {
	Trigger     string            `json:"trigger"`
	Metrics     map[string]any    `json:"current_metrics"`
	History     []string          `json:"recent_history"`
	FailedFixes []string          `json:"failed_fixes,omitempty"`
}

type ContextBuilder struct {
	db *storage.DB
}

func NewContextBuilder(db *storage.DB) *ContextBuilder {
	return &ContextBuilder{db: db}
}

func (cb *ContextBuilder) Build(triggerEvent string) (*DiagnosisContext, error) {
	ctx := &DiagnosisContext{
		Trigger: triggerEvent,
		Metrics: make(map[string]any),
	}
	since := time.Now().Add(-24 * time.Hour)
	plugins := []string{"collector-speedtest", "collector-linktest", "collector-dns", "collector-ping"}
	for _, p := range plugins {
		metrics, _ := cb.db.GetMetricsSince(p, since)
		if len(metrics) > 0 {
			latest := metrics[0]
			ctx.Metrics[p+"."+latest.Name] = latest.Value
		}
	}
	events, _ := cb.db.GetRecentEvents(10)
	for _, e := range events {
		ctx.History = append(ctx.History, fmt.Sprintf("[%s] %s: %s", e.Timestamp.Format("15:04"), e.Type, e.Payload))
	}
	return ctx, nil
}

func (ctx *DiagnosisContext) ToJSON() string {
	data, _ := json.MarshalIndent(ctx, "", "  ")
	return string(data)
}
