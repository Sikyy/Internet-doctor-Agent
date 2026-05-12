package storage

import (
	"os"
	"testing"
	"time"
)

func TestNewDB_CreatesTablesOnInit(t *testing.T) {
	path := t.TempDir() + "/test.db"
	db, err := NewDB(path)
	if err != nil {
		t.Fatalf("NewDB failed: %v", err)
	}
	defer db.Close()

	tables := []string{"metrics", "events", "diagnosis_records", "config"}
	for _, table := range tables {
		var name string
		err := db.QueryRow("SELECT name FROM sqlite_master WHERE type='table' AND name=?", table).Scan(&name)
		if err != nil {
			t.Errorf("table %q not created: %v", table, err)
		}
	}
}

func TestInsertAndGetMetric(t *testing.T) {
	db := newTestDB(t)

	m := &Metric{
		PluginName: "ping",
		Name:       "latency_ms",
		Value:      42.5,
		Unit:       "ms",
		Tags:       `{"host":"8.8.8.8"}`,
		Timestamp:  time.Now().UTC(),
	}

	if err := db.InsertMetric(m); err != nil {
		t.Fatalf("InsertMetric failed: %v", err)
	}

	got, err := db.GetLatestMetric("ping", "latency_ms")
	if err != nil {
		t.Fatalf("GetLatestMetric failed: %v", err)
	}
	if got.Value != 42.5 {
		t.Errorf("expected value 42.5, got %v", got.Value)
	}
	if got.PluginName != "ping" {
		t.Errorf("expected plugin_name ping, got %v", got.PluginName)
	}
}

func TestGetMetricsSince(t *testing.T) {
	db := newTestDB(t)

	now := time.Now().UTC()
	for i, v := range []float64{1.0, 2.0, 3.0} {
		err := db.InsertMetric(&Metric{
			PluginName: "dns",
			Name:       "resolve_ms",
			Value:      v,
			Unit:       "ms",
			Tags:       "{}",
			Timestamp:  now.Add(time.Duration(i) * time.Second),
		})
		if err != nil {
			t.Fatalf("InsertMetric failed: %v", err)
		}
	}

	metrics, err := db.GetMetricsSince("dns", now.Add(-time.Minute))
	if err != nil {
		t.Fatalf("GetMetricsSince failed: %v", err)
	}
	if len(metrics) != 3 {
		t.Errorf("expected 3 metrics, got %d", len(metrics))
	}
}

func TestInsertAndGetEvent(t *testing.T) {
	db := newTestDB(t)

	e := &Event{
		Type:      "alert",
		Source:    "ping-plugin",
		Payload:   `{"latency":200}`,
		Level:     "warn",
		Timestamp: time.Now().UTC(),
	}

	id, err := db.InsertEvent(e)
	if err != nil {
		t.Fatalf("InsertEvent failed: %v", err)
	}
	if id == 0 {
		t.Error("expected non-zero ID from InsertEvent")
	}

	events, err := db.GetRecentEvents(10)
	if err != nil {
		t.Fatalf("GetRecentEvents failed: %v", err)
	}
	if len(events) != 1 {
		t.Fatalf("expected 1 event, got %d", len(events))
	}
	if events[0].Type != "alert" {
		t.Errorf("expected type alert, got %v", events[0].Type)
	}
}

func TestGetEventsByType(t *testing.T) {
	db := newTestDB(t)

	for _, typ := range []string{"alert", "alert", "info"} {
		_, err := db.InsertEvent(&Event{
			Type:      typ,
			Source:    "test",
			Payload:   "{}",
			Level:     "info",
			Timestamp: time.Now().UTC(),
		})
		if err != nil {
			t.Fatalf("InsertEvent failed: %v", err)
		}
	}

	alerts, err := db.GetEventsByType("alert", 10)
	if err != nil {
		t.Fatalf("GetEventsByType failed: %v", err)
	}
	if len(alerts) != 2 {
		t.Errorf("expected 2 alerts, got %d", len(alerts))
	}
}

func TestInsertAndResolveDiagnosis(t *testing.T) {
	db := newTestDB(t)

	resolved := false
	d := &DiagnosisRecord{
		TriggerEvent: "high_latency",
		Context:      `{"latency_ms":500}`,
		AIResponse:   "Possible DNS issue",
		Confidence:   "medium",
		ActionsJSON:  `["flush_dns","restart_resolver"]`,
		Resolved:     &resolved,
		Timestamp:    time.Now().UTC(),
	}

	id, err := db.InsertDiagnosis(d)
	if err != nil {
		t.Fatalf("InsertDiagnosis failed: %v", err)
	}
	if id == 0 {
		t.Error("expected non-zero ID from InsertDiagnosis")
	}

	count, err := db.GetRecentUnresolvedCount()
	if err != nil {
		t.Fatalf("GetRecentUnresolvedCount failed: %v", err)
	}
	if count != 1 {
		t.Errorf("expected 1 unresolved, got %d", count)
	}

	if err := db.UpdateDiagnosisResolved(id, true); err != nil {
		t.Fatalf("UpdateDiagnosisResolved failed: %v", err)
	}

	count, err = db.GetRecentUnresolvedCount()
	if err != nil {
		t.Fatalf("GetRecentUnresolvedCount after resolve failed: %v", err)
	}
	if count != 0 {
		t.Errorf("expected 0 unresolved after resolve, got %d", count)
	}
}

// newTestDB is a test helper that creates an in-memory DB.
func newTestDB(t *testing.T) *DB {
	t.Helper()
	// Use file-based temp DB to avoid shared memory issues
	path := t.TempDir() + "/test.db"
	// Ensure temp dir cleanup
	_ = os.MkdirAll(t.TempDir(), 0755)
	db, err := NewDB(path)
	if err != nil {
		t.Fatalf("newTestDB: %v", err)
	}
	t.Cleanup(func() { db.Close() })
	return db
}
