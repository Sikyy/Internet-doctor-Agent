package storage

import "time"

type Metric struct {
	ID         int64     `db:"id"`
	PluginName string    `db:"plugin_name"`
	Name       string    `db:"name"`
	Value      float64   `db:"value"`
	Unit       string    `db:"unit"`
	Tags       string    `db:"tags"`
	Timestamp  time.Time `db:"timestamp"`
}

type Event struct {
	ID        int64     `db:"id"`
	Type      string    `db:"type"`
	Source    string    `db:"source"`
	Payload   string    `db:"payload"`
	Level     string    `db:"level"`
	Timestamp time.Time `db:"timestamp"`
}

type DiagnosisRecord struct {
	ID           int64      `db:"id"`
	TriggerEvent string     `db:"trigger_event"`
	Context      string     `db:"context"`
	AIResponse   string     `db:"ai_response"`
	Confidence   string     `db:"confidence"`
	ActionsJSON  string     `db:"actions"`
	Resolved     *bool      `db:"resolved"`
	ResolvedAt   *time.Time `db:"resolved_at"`
	Timestamp    time.Time  `db:"timestamp"`
}

type Notification struct {
	ID        int64     `db:"id"        json:"id"`
	Title     string    `db:"title"     json:"title"`
	Body      string    `db:"body"      json:"body"`
	Severity  string    `db:"severity"  json:"severity"`
	Source    string    `db:"source"    json:"source"`
	Category  string    `db:"category"  json:"category"`
	Read      bool      `db:"read"      json:"read"`
	Dismissed bool      `db:"dismissed" json:"dismissed"`
	Timestamp time.Time `db:"timestamp" json:"timestamp"`
}
