package eventbus

import (
	"sync"
	"testing"
	"time"
)

func TestBus_PubSub(t *testing.T) {
	bus := New()
	var received []Event
	var mu sync.Mutex

	bus.Subscribe("speed.anomaly", func(e Event) {
		mu.Lock()
		received = append(received, e)
		mu.Unlock()
	})

	bus.Publish(Event{
		Type:    "speed.anomaly",
		Source:  "collector-speedtest",
		Payload: map[string]any{"download_mbps": 500, "expected_mbps": 1000},
	})

	time.Sleep(50 * time.Millisecond)
	mu.Lock()
	defer mu.Unlock()
	if len(received) != 1 {
		t.Fatalf("expected 1 event, got %d", len(received))
	}
	if received[0].Source != "collector-speedtest" {
		t.Errorf("wrong source: %s", received[0].Source)
	}
}

func TestBus_MultipleSubscribers(t *testing.T) {
	bus := New()
	count := 0
	var mu sync.Mutex

	for i := 0; i < 3; i++ {
		bus.Subscribe("test.event", func(e Event) {
			mu.Lock()
			count++
			mu.Unlock()
		})
	}

	bus.Publish(Event{Type: "test.event", Source: "test"})
	time.Sleep(50 * time.Millisecond)

	mu.Lock()
	defer mu.Unlock()
	if count != 3 {
		t.Errorf("expected 3 handler calls, got %d", count)
	}
}
