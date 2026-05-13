package alerting

import (
	"os"
	"path/filepath"
	"sync"
	"testing"
	"time"

	"github.com/Sikyy/Internet-doctor-Agent/internal/eventbus"
	"github.com/Sikyy/Internet-doctor-Agent/internal/storage"
)

func testDB(t *testing.T) *storage.DB {
	t.Helper()
	dir := t.TempDir()
	db, err := storage.NewDB(filepath.Join(dir, "test.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { db.Close() })
	return db
}

func TestEvaluatorFiresOnLowSpeed(t *testing.T) {
	db := testDB(t)
	bus := eventbus.New()

	var mu sync.Mutex
	var pushed []any
	broadcast := func(msg any) {
		mu.Lock()
		pushed = append(pushed, msg)
		mu.Unlock()
	}

	eval := New(db, bus, broadcast, nil)
	eval.Start()

	// Publish a speed result with low download
	bus.Publish(eventbus.Event{
		Type:   "speed.result",
		Source: "collector-speedtest",
		Payload: map[string]any{
			"download": 3.5,
			"upload":   10.0,
		},
	})

	// Wait for async handler
	time.Sleep(100 * time.Millisecond)

	mu.Lock()
	defer mu.Unlock()

	if len(pushed) == 0 {
		t.Fatal("expected notification to be pushed")
	}

	notif := pushed[0].(PushNotification)
	if notif.Type != "notification" {
		t.Errorf("expected type 'notification', got %q", notif.Type)
	}
	if notif.Severity != "critical" {
		t.Errorf("expected severity 'critical' for 3.5 Mbps, got %q", notif.Severity)
	}
	if notif.Category != "speed_low" {
		t.Errorf("expected category 'speed_low', got %q", notif.Category)
	}
	if notif.ID == 0 {
		t.Error("expected notification to be persisted with non-zero ID")
	}

	// Verify persisted in DB
	notifs, err := db.GetNotifications(10)
	if err != nil {
		t.Fatal(err)
	}
	if len(notifs) != 1 {
		t.Fatalf("expected 1 notification in DB, got %d", len(notifs))
	}
	if notifs[0].Severity != "critical" {
		t.Errorf("DB severity: got %q, want 'critical'", notifs[0].Severity)
	}
}

func TestEvaluatorCooldown(t *testing.T) {
	db := testDB(t)
	bus := eventbus.New()

	var mu sync.Mutex
	var count int
	broadcast := func(msg any) {
		mu.Lock()
		count++
		mu.Unlock()
	}

	eval := New(db, bus, broadcast, nil)
	eval.cooldown = 1 * time.Hour // Long cooldown
	eval.Start()

	// Fire same event twice
	for i := 0; i < 2; i++ {
		bus.Publish(eventbus.Event{
			Type:   "speed.result",
			Source: "test",
			Payload: map[string]any{
				"download": 3.0,
				"upload":   10.0,
			},
		})
		time.Sleep(50 * time.Millisecond)
	}

	time.Sleep(100 * time.Millisecond)
	mu.Lock()
	defer mu.Unlock()

	if count != 1 {
		t.Errorf("expected 1 notification (cooldown should suppress), got %d", count)
	}
}

func TestEvaluatorHighLatency(t *testing.T) {
	db := testDB(t)
	bus := eventbus.New()

	var mu sync.Mutex
	var pushed []PushNotification
	broadcast := func(msg any) {
		mu.Lock()
		if n, ok := msg.(PushNotification); ok {
			pushed = append(pushed, n)
		}
		mu.Unlock()
	}

	eval := New(db, bus, broadcast, nil)
	eval.Start()

	bus.Publish(eventbus.Event{
		Type:   "ping.result",
		Source: "collector-ping",
		Payload: map[string]any{
			"latency": 250.0,
			"loss":    0.0,
		},
	})

	time.Sleep(100 * time.Millisecond)

	mu.Lock()
	defer mu.Unlock()

	if len(pushed) == 0 {
		t.Fatal("expected notification for high latency")
	}
	if pushed[0].Severity != "critical" {
		t.Errorf("expected 'critical' for 250ms latency, got %q", pushed[0].Severity)
	}
}

func TestEvaluatorPacketLoss(t *testing.T) {
	db := testDB(t)
	bus := eventbus.New()

	var mu sync.Mutex
	var pushed []PushNotification
	broadcast := func(msg any) {
		mu.Lock()
		if n, ok := msg.(PushNotification); ok {
			pushed = append(pushed, n)
		}
		mu.Unlock()
	}

	eval := New(db, bus, broadcast, nil)
	eval.Start()

	bus.Publish(eventbus.Event{
		Type:   "ping.result",
		Source: "collector-ping",
		Payload: map[string]any{
			"latency": 30.0,
			"loss":    8.0,
		},
	})

	time.Sleep(100 * time.Millisecond)

	mu.Lock()
	defer mu.Unlock()

	if len(pushed) == 0 {
		t.Fatal("expected notification for packet loss")
	}
	if pushed[0].Category != "packet_loss" {
		t.Errorf("expected category 'packet_loss', got %q", pushed[0].Category)
	}
}

func TestNotificationStorageCRUD(t *testing.T) {
	db := testDB(t)

	// Insert
	n := &storage.Notification{
		Title:    "Test alert",
		Body:     "Some body text",
		Severity: "warning",
		Source:   "test",
		Category: "test_cat",
	}
	id, err := db.InsertNotification(n)
	if err != nil {
		t.Fatal(err)
	}
	if id == 0 {
		t.Fatal("expected non-zero ID")
	}

	// List
	notifs, err := db.GetNotifications(10)
	if err != nil {
		t.Fatal(err)
	}
	if len(notifs) != 1 {
		t.Fatalf("expected 1, got %d", len(notifs))
	}
	if notifs[0].Read {
		t.Error("expected unread")
	}

	// Unread count
	count, err := db.GetUnreadCount()
	if err != nil {
		t.Fatal(err)
	}
	if count != 1 {
		t.Errorf("expected 1 unread, got %d", count)
	}

	// Mark read
	if err := db.MarkNotificationRead(id); err != nil {
		t.Fatal(err)
	}
	count, _ = db.GetUnreadCount()
	if count != 0 {
		t.Errorf("expected 0 unread after mark read, got %d", count)
	}

	// Dismiss
	if err := db.DismissNotification(id); err != nil {
		t.Fatal(err)
	}
	notifs, _ = db.GetNotifications(10)
	if len(notifs) != 0 {
		t.Errorf("expected 0 after dismiss, got %d", len(notifs))
	}
}

func TestMain(m *testing.M) {
	os.Exit(m.Run())
}
