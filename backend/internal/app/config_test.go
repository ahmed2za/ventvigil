package app

import (
	"log/slog"
	"strings"
	"testing"
	"time"
)

func env(m map[string]string) func(string) string { return func(k string) string { return m[k] } }

func TestLoadConfigDefaults(t *testing.T) {
	c, err := LoadConfig(env(map[string]string{
		"VENTVIGIL_DATABASE_URL": "postgres://x", "VENTVIGIL_MQTT_URL": "mqtt://y:1883",
	}))
	if err != nil {
		t.Fatal(err)
	}
	if c.HTTPAddr != ":8080" || c.PublishInterval != 30*time.Second || c.TrustProxy || c.LogLevel != slog.LevelInfo || c.MQTTClientID != "ventvigil-backend" {
		t.Fatalf("%+v", c)
	}
}

func TestLoadConfigReportsEveryProblem(t *testing.T) {
	_, err := LoadConfig(env(map[string]string{
		"VENTVIGIL_PUBLISH_INTERVAL": "10ms", "VENTVIGIL_TRUST_PROXY": "maybe",
		"VENTVIGIL_LOG_LEVEL": "loud", "VENTVIGIL_OWNER_EMAIL": "a@b.co",
	}))
	for _, want := range []string{"DATABASE_URL", "MQTT_URL", "OWNER_PASSWORD", "PUBLISH_INTERVAL", "TRUST_PROXY", "LOG_LEVEL"} {
		if err == nil || !strings.Contains(err.Error(), want) {
			t.Errorf("missing %s in %v", want, err)
		}
	}
}
