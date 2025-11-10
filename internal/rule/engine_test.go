package rule

import (
	"testing"
	"time"

	"github.com/voltedge/scada/pkg/models"
)

func TestEngineMatchRulesModes(t *testing.T) {
	engine := NewEngine()
	rules := []models.Rule{
		{
			ID:        "instant",
			Name:      "Instant Rule",
			DeviceID:  "device-1",
			SensorID:  "sensor_1",
			Condition: "value > 10",
			Enabled:   true,
		},
		{
			ID:        "duration",
			Name:      "Duration Rule",
			Type:      models.RuleTypeDuration,
			Duration:  "30s",
			DeviceID:  "device-1",
			SensorID:  "sensor_2",
			Condition: "value > 50",
			Enabled:   true,
		},
		{
			ID:        "count",
			Name:      "Count Rule",
			Type:      models.RuleTypeCount,
			Threshold: 3,
			Window:    "1m",
			DeviceID:  "device-1",
			SensorID:  "sensor_3",
			Condition: "value > 70",
			Enabled:   true,
		},
	}

	if err := engine.LoadRules(rules); err != nil {
		t.Fatalf("LoadRules failed: %v", err)
	}

	base := time.Date(2025, 11, 4, 7, 8, 9, 0, time.UTC)

	// Instant rule should match immediately.
	matches := engine.MatchRules(sensor("device-1", "sensor_1", 15, base))
	assertMatch(t, matches, 1, "instant", map[string]string{
		"match_type": "instant",
	})

	// Duration rule should only trigger after 30s of continuous condition.
	matches = engine.MatchRules(sensor("device-1", "sensor_2", 60, base))
	if len(matches) != 0 {
		t.Fatalf("expected no match before duration threshold, got %d", len(matches))
	}
	matches = engine.MatchRules(sensor("device-1", "sensor_2", 60, base.Add(20*time.Second)))
	if len(matches) != 0 {
		t.Fatalf("expected no match before duration threshold, got %d", len(matches))
	}
	matches = engine.MatchRules(sensor("device-1", "sensor_2", 60, base.Add(35*time.Second)))
	assertMatch(t, matches, 1, "duration", map[string]string{
		"match_type":       "duration",
		"duration":         "30s",
		"duration_seconds": "35",
	})
	// Condition falls below threshold -> reset state
	matches = engine.MatchRules(sensor("device-1", "sensor_2", 40, base.Add(40*time.Second)))
	if len(matches) != 0 {
		t.Fatalf("expected no match after condition reset, got %d", len(matches))
	}
	// Start another sustained sequence
	matches = engine.MatchRules(sensor("device-1", "sensor_2", 55, base.Add(50*time.Second)))
	if len(matches) != 0 {
		t.Fatalf("expected no match before second duration threshold, got %d", len(matches))
	}
	matches = engine.MatchRules(sensor("device-1", "sensor_2", 55, base.Add(90*time.Second)))
	assertMatch(t, matches, 1, "duration", nil)

	// Count rule: trigger when 3 occurrences within 1 minute.
	matches = engine.MatchRules(sensor("device-1", "sensor_3", 80, base))
	if len(matches) != 0 {
		t.Fatalf("expected no match before reaching threshold, got %d", len(matches))
	}
	matches = engine.MatchRules(sensor("device-1", "sensor_3", 85, base.Add(10*time.Second)))
	if len(matches) != 0 {
		t.Fatalf("expected no match before reaching threshold, got %d", len(matches))
	}
	matches = engine.MatchRules(sensor("device-1", "sensor_3", 90, base.Add(20*time.Second)))
	assertMatch(t, matches, 1, "count", map[string]string{
		"match_type":       "count",
		"occurrence_count": "3",
	})
	// Additional occurrence within window should not trigger again immediately.
	matches = engine.MatchRules(sensor("device-1", "sensor_3", 95, base.Add(30*time.Second)))
	if len(matches) != 0 {
		t.Fatalf("expected no match after threshold already met, got %d", len(matches))
	}
	// After window passes and count drops below threshold, trigger again.
	matches = engine.MatchRules(sensor("device-1", "sensor_3", 85, base.Add(2*time.Minute)))
	if len(matches) != 0 {
		t.Fatalf("expected no match after window reset, got %d", len(matches))
	}
	matches = engine.MatchRules(sensor("device-1", "sensor_3", 90, base.Add(2*time.Minute+10*time.Second)))
	if len(matches) != 0 {
		t.Fatalf("expected no match before threshold regained, got %d", len(matches))
	}
	matches = engine.MatchRules(sensor("device-1", "sensor_3", 95, base.Add(2*time.Minute+20*time.Second)))
	assertMatch(t, matches, 1, "count", nil)
}

func sensor(deviceID, sensorID string, value float64, ts time.Time) *models.SensorData {
	return &models.SensorData{
		DeviceID:  deviceID,
		SensorID:  sensorID,
		Value:     value,
		Timestamp: ts,
		Metadata:  make(map[string]string),
	}
}

func assertMatch(t *testing.T, matches []MatchResult, expected int, ruleID string, metadata map[string]string) {
	t.Helper()
	if len(matches) != expected {
		t.Fatalf("expected %d matches, got %d", expected, len(matches))
	}
	if matches[0].Rule.ID != ruleID {
		t.Fatalf("expected rule %s, got %s", ruleID, matches[0].Rule.ID)
	}
	for k, v := range metadata {
		if matches[0].Metadata[k] != v {
			t.Fatalf("expected metadata %s=%s, got %s", k, v, matches[0].Metadata[k])
		}
	}
	if matches[0].Metadata == nil {
		t.Fatalf("expected metadata to be populated")
	}
	if _, ok := matches[0].Metadata["match_type"]; !ok {
		t.Fatalf("expected match_type metadata to be present")
	}
}
