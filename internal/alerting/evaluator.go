// Package alerting evaluates incoming events against thresholds
// and produces notifications for anomalous conditions.
package alerting

import (
	"context"
	"encoding/json"
	"fmt"
	"log/slog"
	"sync"
	"time"

	"github.com/Sikyy/Internet-doctor-Agent/internal/eventbus"
	"github.com/Sikyy/Internet-doctor-Agent/internal/storage"
)

// Notification pushed to WebSocket clients in real time.
type PushNotification struct {
	ID        int64  `json:"id"`
	Type      string `json:"type"`      // always "notification"
	Title     string `json:"title"`
	Body      string `json:"body"`
	Severity  string `json:"severity"`  // info | warning | critical
	Category  string `json:"category"`
	Source    string `json:"source"`
	Timestamp int64  `json:"timestamp"` // unix ms
}

// BroadcastFunc sends a push notification to all WS clients.
type BroadcastFunc func(msg any)

// DiagnoseFunc triggers an AI diagnosis with the given reason.
type DiagnoseFunc func(ctx context.Context, trigger string)

// Evaluator watches the event bus for anomalies and generates notifications.
type Evaluator struct {
	mu        sync.Mutex
	db        *storage.DB
	bus       *eventbus.Bus
	broadcast BroadcastFunc
	diagnose  DiagnoseFunc
	logger    *slog.Logger

	// Cooldown: don't re-alert for the same category within this window.
	cooldowns    map[string]time.Time
	cooldown     time.Duration
	diagCooldown time.Duration
	lastDiag     time.Time
}

func New(db *storage.DB, bus *eventbus.Bus, broadcast BroadcastFunc, logger *slog.Logger) *Evaluator {
	if logger == nil {
		logger = slog.Default()
	}
	return &Evaluator{
		db:           db,
		bus:          bus,
		broadcast:    broadcast,
		logger:       logger,
		cooldowns:    make(map[string]time.Time),
		cooldown:     10 * time.Minute,
		diagCooldown: 15 * time.Minute,
	}
}

// SetDiagnoseFunc sets the function called to trigger AI diagnosis on anomalies.
func (e *Evaluator) SetDiagnoseFunc(fn DiagnoseFunc) {
	e.mu.Lock()
	defer e.mu.Unlock()
	e.diagnose = fn
}

// Start subscribes to relevant event types.
func (e *Evaluator) Start() {
	e.bus.Subscribe("speed.result", e.onSpeedResult)
	e.bus.Subscribe("ping.result", e.onPingResult)
	e.bus.Subscribe("dns.result", e.onDNSResult)
	e.bus.Subscribe("dns.anomaly", e.onDNSAnomaly)
	e.bus.Subscribe("speed.anomaly", e.onSpeedAnomaly)
	e.bus.Subscribe("link.result", e.onLinkResult)
	e.bus.Subscribe("diagnosis.result", e.onDiagnosisResult)
	e.logger.Info("alert evaluator started")
}

// --- Event handlers ---

func (e *Evaluator) onSpeedResult(ev eventbus.Event) {
	download, _ := getFloat(ev.Payload, "download")
	upload, _ := getFloat(ev.Payload, "upload")

	if download > 0 && download < 5 {
		e.fire("speed_low", "critical", "network",
			"Download speed critically low",
			fmt.Sprintf("Download speed is %.1f Mbps, which is very slow and may impact streaming, video calls, and normal browsing.", download),
		)
	} else if download > 0 && download < 15 {
		e.fire("speed_low", "warning", "network",
			"Download speed is low",
			fmt.Sprintf("Download speed is %.1f Mbps. Video streaming and large downloads may be affected.", download),
		)
	}

	if upload > 0 && upload < 2 {
		e.fire("upload_low", "warning", "network",
			"Upload speed is low",
			fmt.Sprintf("Upload speed is %.1f Mbps. Video calls and file uploads may be slow.", upload),
		)
	}
}

func (e *Evaluator) onPingResult(ev eventbus.Event) {
	latency, _ := getFloat(ev.Payload, "latency")
	loss, _ := getFloat(ev.Payload, "loss")

	if loss > 5 {
		e.fire("packet_loss", "critical", "network",
			"High packet loss detected",
			fmt.Sprintf("Packet loss is %.1f%%. This will cause disconnections, call drops, and lag.", loss),
		)
	} else if loss > 1 {
		e.fire("packet_loss", "warning", "network",
			"Packet loss detected",
			fmt.Sprintf("Packet loss is %.1f%%. You may notice occasional lag or dropped connections.", loss),
		)
	}

	if latency > 200 {
		e.fire("high_latency", "critical", "network",
			"Very high latency",
			fmt.Sprintf("Ping latency is %.0f ms. Gaming, video calls, and real-time apps will be severely affected.", latency),
		)
	} else if latency > 80 {
		e.fire("high_latency", "warning", "network",
			"Latency is elevated",
			fmt.Sprintf("Ping latency is %.0f ms. Online gaming and video calls may experience lag.", latency),
		)
	}
}

func (e *Evaluator) onDNSResult(ev eventbus.Event) {
	latency, _ := getFloat(ev.Payload, "latency")
	if latency > 500 {
		e.fire("dns_slow", "warning", "dns",
			"DNS resolution is slow",
			fmt.Sprintf("DNS queries take %.0f ms. Web pages may load slowly on first visit.", latency),
		)
	}
}

func (e *Evaluator) onDNSAnomaly(ev eventbus.Event) {
	summary, _ := ev.Payload["summary"].(string)
	if summary == "" {
		summary = "DNS anomaly detected — possible DNS hijacking or misconfiguration."
	}
	e.fire("dns_anomaly", "critical", "dns",
		"DNS anomaly detected",
		summary,
	)
}

func (e *Evaluator) onSpeedAnomaly(ev eventbus.Event) {
	summary, _ := ev.Payload["summary"].(string)
	if summary == "" {
		summary = "Network speed dropped significantly below normal levels."
	}
	e.fire("speed_anomaly", "warning", "network",
		"Speed anomaly detected",
		summary,
	)
}

func (e *Evaluator) onLinkResult(ev eventbus.Event) {
	bandwidth, _ := getFloat(ev.Payload, "bandwidth")
	if bandwidth > 0 && bandwidth < 10 {
		e.fire("lan_slow", "warning", "network",
			"LAN bandwidth is low",
			fmt.Sprintf("Local network bandwidth measured %.1f Mbps. WiFi interference or congestion may be the cause.", bandwidth),
		)
	}
}

func (e *Evaluator) onDiagnosisResult(ev eventbus.Event) {
	confidence, _ := ev.Payload["confidence"].(string)
	rootCause, _ := ev.Payload["root_cause"].(string)
	explanation, _ := ev.Payload["explanation"].(string)

	if confidence == "high" && rootCause != "" {
		body := rootCause
		if explanation != "" {
			// Take first 200 chars of explanation as body
			if len(explanation) > 200 {
				body = explanation[:200] + "…"
			} else {
				body = explanation
			}
		}
		e.fire("diagnosis", "warning", "diagnosis",
			"Network issue identified",
			body,
		)
	}
}

// --- Core ---

func (e *Evaluator) fire(category, severity, source, title, body string) {
	e.mu.Lock()
	if last, ok := e.cooldowns[category]; ok && time.Since(last) < e.cooldown {
		e.mu.Unlock()
		return // Still in cooldown
	}
	e.cooldowns[category] = time.Now()
	shouldDiagnose := e.diagnose != nil &&
		(severity == "critical" || severity == "warning") &&
		time.Since(e.lastDiag) > e.diagCooldown
	if shouldDiagnose {
		e.lastDiag = time.Now()
	}
	e.mu.Unlock()

	notif := &storage.Notification{
		Title:    title,
		Body:     body,
		Severity: severity,
		Source:   source,
		Category: category,
	}

	id, err := e.db.InsertNotification(notif)
	if err != nil {
		e.logger.Error("failed to save notification", "error", err)
		return
	}

	e.logger.Info("alert fired", "category", category, "severity", severity, "title", title)

	push := PushNotification{
		ID:        id,
		Type:      "notification",
		Title:     title,
		Body:      body,
		Severity:  severity,
		Category:  category,
		Source:    source,
		Timestamp: time.Now().UnixMilli(),
	}
	e.broadcast(push)

	// Trigger AI diagnosis in background for anomalies
	if shouldDiagnose {
		go func() {
			trigger := fmt.Sprintf("auto_alert: [%s] %s — %s", severity, title, body)
			ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
			defer cancel()
			e.logger.Info("auto-diagnosis triggered", "trigger", category)
			e.diagnose(ctx, trigger)
		}()
	}
}

func getFloat(m map[string]any, key string) (float64, bool) {
	v, ok := m[key]
	if !ok {
		return 0, false
	}
	switch n := v.(type) {
	case float64:
		return n, true
	case float32:
		return float64(n), true
	case int:
		return float64(n), true
	case int64:
		return float64(n), true
	case json.Number:
		f, err := n.Float64()
		return f, err == nil
	}
	return 0, false
}
