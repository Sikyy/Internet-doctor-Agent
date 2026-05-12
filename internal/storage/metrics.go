package storage

import "time"

// InsertMetric persists a single metric data point.
func (db *DB) InsertMetric(m *Metric) error {
	_, err := db.Exec(
		"INSERT INTO metrics (plugin_name, name, value, unit, tags, timestamp) VALUES (?, ?, ?, ?, ?, ?)",
		m.PluginName, m.Name, m.Value, m.Unit, m.Tags, m.Timestamp,
	)
	return err
}

// GetMetricsSince returns all metrics for a plugin recorded at or after since,
// ordered newest first.
func (db *DB) GetMetricsSince(pluginName string, since time.Time) ([]Metric, error) {
	var metrics []Metric
	err := db.Select(&metrics,
		"SELECT * FROM metrics WHERE plugin_name = ? AND timestamp >= ? ORDER BY timestamp DESC",
		pluginName, since,
	)
	return metrics, err
}

// GetLatestMetric returns the most recent metric with the given plugin name and metric name.
func (db *DB) GetLatestMetric(pluginName, name string) (*Metric, error) {
	var m Metric
	err := db.Get(&m,
		"SELECT * FROM metrics WHERE plugin_name = ? AND name = ? ORDER BY timestamp DESC LIMIT 1",
		pluginName, name,
	)
	if err != nil {
		return nil, err
	}
	return &m, nil
}

// GetAllLatestMetrics returns the most recent metric for each (plugin_name, name) pair.
func (db *DB) GetAllLatestMetrics() ([]Metric, error) {
	var metrics []Metric
	err := db.Select(&metrics,
		`SELECT m.* FROM metrics m
		 INNER JOIN (
		   SELECT plugin_name, name, MAX(timestamp) as max_ts
		   FROM metrics GROUP BY plugin_name, name
		 ) latest ON m.plugin_name = latest.plugin_name
		   AND m.name = latest.name AND m.timestamp = latest.max_ts`,
	)
	if metrics == nil {
		metrics = []Metric{}
	}
	return metrics, err
}
