package storage

// InsertEvent persists an event and returns its auto-generated ID.
func (db *DB) InsertEvent(e *Event) (int64, error) {
	result, err := db.Exec(
		"INSERT INTO events (type, source, payload, level, timestamp) VALUES (?, ?, ?, ?, ?)",
		e.Type, e.Source, e.Payload, e.Level, e.Timestamp,
	)
	if err != nil {
		return 0, err
	}
	return result.LastInsertId()
}

// GetRecentEvents returns the most recent events up to limit, ordered newest first.
func (db *DB) GetRecentEvents(limit int) ([]Event, error) {
	var events []Event
	err := db.Select(&events,
		"SELECT * FROM events ORDER BY timestamp DESC LIMIT ?", limit,
	)
	return events, err
}

// GetEventsByType returns events matching eventType, ordered newest first, up to limit.
func (db *DB) GetEventsByType(eventType string, limit int) ([]Event, error) {
	var events []Event
	err := db.Select(&events,
		"SELECT * FROM events WHERE type = ? ORDER BY timestamp DESC LIMIT ?",
		eventType, limit,
	)
	return events, err
}
