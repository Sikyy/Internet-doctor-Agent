package ai

import (
	"encoding/json"
	"fmt"
	"time"

	"github.com/Sikyy/Internet-doctor-Agent/internal/storage"
)

type NetworkDevice struct {
	IP       string `json:"ip"`
	MAC      string `json:"mac,omitempty"`
	Hostname string `json:"hostname,omitempty"`
	Vendor   string `json:"vendor,omitempty"`
	DevType  string `json:"type,omitempty"`
	ConnType string `json:"conn,omitempty"`
	IsLocal  bool   `json:"is_local,omitempty"`
}

type NetworkSnapshot struct {
	GatewayIP   string          `json:"gateway_ip"`
	RouterBrand string          `json:"router_brand,omitempty"`
	RouterModel string          `json:"router_model,omitempty"`
	WANIP       string          `json:"wan_ip,omitempty"`
	DoubleNAT   bool            `json:"double_nat,omitempty"`
	HopCount    int             `json:"hop_count,omitempty"`
	Devices     []NetworkDevice `json:"devices"`
	WiFiSSIDs   []string        `json:"wifi_ssids,omitempty"`
	WiFiBands   []string        `json:"wifi_bands,omitempty"`
	DeviceCount int             `json:"device_count"`
}

// NetworkSnapshotProvider returns current network state for AI context.
type NetworkSnapshotProvider interface {
	GetNetworkSnapshot() *NetworkSnapshot
}

type DiagnosisContext struct {
	Trigger     string           `json:"trigger"`
	Metrics     map[string]any   `json:"current_metrics"`
	Network     *NetworkSnapshot `json:"network,omitempty"`
	History     []string         `json:"recent_history"`
	FailedFixes []string         `json:"failed_fixes,omitempty"`
}

type ContextBuilder struct {
	db       *storage.DB
	netSnap  NetworkSnapshotProvider
}

func NewContextBuilder(db *storage.DB) *ContextBuilder {
	return &ContextBuilder{db: db}
}

func (cb *ContextBuilder) SetNetworkProvider(p NetworkSnapshotProvider) {
	cb.netSnap = p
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

	if cb.netSnap != nil {
		ctx.Network = cb.netSnap.GetNetworkSnapshot()
	}

	return ctx, nil
}

func (ctx *DiagnosisContext) ToJSON() string {
	data, _ := json.MarshalIndent(ctx, "", "  ")
	return string(data)
}
