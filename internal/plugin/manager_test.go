package plugin

import (
	"os"
	"path/filepath"
	"testing"
)

func TestParseManifest(t *testing.T) {
	dir := t.TempDir()
	yaml := `name: speed-test
version: 1.0.0
type: collector
description: Speed test plugin
platforms: [linux, darwin, windows]
schedule: "*/30 * * * *"
risk_level: low
events:
  publishes: [speed.result, speed.anomaly]
  subscribes: [schedule.trigger]
`
	path := filepath.Join(dir, "plugin.yaml")
	os.WriteFile(path, []byte(yaml), 0644)

	m, err := ParseManifest(path)
	if err != nil {
		t.Fatalf("ParseManifest: %v", err)
	}
	if m.Name != "speed-test" {
		t.Errorf("name = %q, want speed-test", m.Name)
	}
	if m.Type != "collector" {
		t.Errorf("type = %q, want collector", m.Type)
	}
	if m.RiskLevel != "low" {
		t.Errorf("risk_level = %q, want low", m.RiskLevel)
	}
	if len(m.Events.Publishes) != 2 {
		t.Errorf("publishes count = %d, want 2", len(m.Events.Publishes))
	}
}
