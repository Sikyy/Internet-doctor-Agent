package storage

import "time"

// InsertDiagnosis persists a diagnosis record and returns its auto-generated ID.
func (db *DB) InsertDiagnosis(d *DiagnosisRecord) (int64, error) {
	result, err := db.Exec(
		`INSERT INTO diagnosis_records (trigger_event, context, ai_response, confidence, actions, resolved, timestamp)
		 VALUES (?, ?, ?, ?, ?, ?, ?)`,
		d.TriggerEvent, d.Context, d.AIResponse, d.Confidence, d.ActionsJSON, d.Resolved, d.Timestamp,
	)
	if err != nil {
		return 0, err
	}
	return result.LastInsertId()
}

// UpdateDiagnosisResolved marks a diagnosis record as resolved (or not) and stamps resolved_at.
func (db *DB) UpdateDiagnosisResolved(id int64, resolved bool) error {
	now := time.Now()
	_, err := db.Exec(
		"UPDATE diagnosis_records SET resolved = ?, resolved_at = ? WHERE id = ?",
		resolved, now, id,
	)
	return err
}

// GetRecentUnresolvedCount returns the number of diagnosis records that are unresolved
// and were created in the last hour.
func (db *DB) GetRecentUnresolvedCount() (int, error) {
	var count int
	err := db.Get(&count,
		`SELECT COUNT(*) FROM diagnosis_records
		 WHERE resolved = false AND timestamp >= datetime('now', '-1 hour')`,
	)
	return count, err
}
