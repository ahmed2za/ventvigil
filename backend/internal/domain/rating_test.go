package domain

import "testing"

func TestRate(t *testing.T) {
	cases := []struct {
		m     Metric
		v     float64
		level Level
		label string
	}{
		{CO2, 420, LevelGood, "good"},
		{CO2, 800, LevelGood, "good"},
		{CO2, 800.1, LevelFair, "fair"},
		{CO2, 1000, LevelFair, "fair"},
		{CO2, 1400, LevelPoor, "poor"},
		{CO2, 1401, LevelBad, "bad"},
		{PM25, 9.0, LevelGood, "good"},
		{PM25, 9.09, LevelGood, "good"}, // truncated to 9.0
		{PM25, 9.1, LevelFair, "moderate"},
		{PM25, 35.4, LevelFair, "moderate"},
		{PM25, 35.5, LevelPoor, "unhealthy for sensitive groups"},
		{PM25, 55.4, LevelPoor, "unhealthy for sensitive groups"},
		{PM25, 55.5, LevelBad, "unhealthy"},
		{Temperature, 19.9, LevelFair, "too cold"},
		{Temperature, 22, LevelGood, "comfortable"},
		{Temperature, 26.1, LevelFair, "too warm"},
		{Humidity, 29, LevelFair, "too dry"},
		{Humidity, 45, LevelGood, "comfortable"},
		{Humidity, 61, LevelFair, "too humid"},
		{Offline, 0, LevelGood, "unknown"},
	}
	for _, c := range cases {
		got := Rate(c.m, c.v)
		if got.Level != c.level || got.Label != c.label {
			t.Errorf("Rate(%s, %v) = %v %q, want %v %q", c.m, c.v, got.Level, got.Label, c.level, c.label)
		}
	}
}

func TestLevelString(t *testing.T) {
	if LevelGood.String() != "good" || LevelBad.String() != "bad" {
		t.Fatal("unexpected level names")
	}
}
