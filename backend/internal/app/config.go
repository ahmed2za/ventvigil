// Package app is the composition root: it reads configuration and wires
// adapters to services.
package app

import (
	"errors"
	"fmt"
	"log/slog"
	"strconv"
	"time"
)

type Config struct {
	DatabaseURL     string
	MQTTURL         string
	MQTTClientID    string
	PKIDir          string // the backend directory written by "ventvigil pki"
	HTTPAddr        string
	PublishInterval time.Duration
	TrustProxy      bool
	LogLevel        slog.Level
	OwnerEmail      string // optional: bootstrap the first owner account
	OwnerPassword   string
	FirebaseKey     string // optional: service-account JSON that turns push on
	ReleaseKey      string // optional: public key (PEM) that firmware must be signed with
}

// LoadConfig reads VENTVIGIL_* variables through getenv (os.Getenv in main).
func LoadConfig(getenv func(string) string) (Config, error) {
	c := Config{
		DatabaseURL:   getenv("VENTVIGIL_DATABASE_URL"),
		MQTTURL:       getenv("VENTVIGIL_MQTT_URL"),
		MQTTClientID:  or(getenv("VENTVIGIL_MQTT_CLIENT_ID"), "ventvigil-backend"),
		HTTPAddr:      or(getenv("VENTVIGIL_HTTP_ADDR"), ":8080"),
		OwnerEmail:    getenv("VENTVIGIL_OWNER_EMAIL"),
		OwnerPassword: getenv("VENTVIGIL_OWNER_PASSWORD"),
		FirebaseKey:   getenv("VENTVIGIL_FIREBASE_KEY"),
	}
	c.ReleaseKey = getenv("VENTVIGIL_RELEASE_KEY")
	c.PKIDir = getenv("VENTVIGIL_PKI_DIR")
	var errs []error
	if c.PKIDir == "" {
		errs = append(errs, errors.New("VENTVIGIL_PKI_DIR is required"))
	}
	if c.DatabaseURL == "" {
		errs = append(errs, errors.New("VENTVIGIL_DATABASE_URL is required"))
	}
	if c.MQTTURL == "" {
		errs = append(errs, errors.New("VENTVIGIL_MQTT_URL is required"))
	}
	if (c.OwnerEmail == "") != (c.OwnerPassword == "") {
		errs = append(errs, errors.New("set both VENTVIGIL_OWNER_EMAIL and VENTVIGIL_OWNER_PASSWORD, or neither"))
	}
	var err error
	if c.PublishInterval, err = time.ParseDuration(or(getenv("VENTVIGIL_PUBLISH_INTERVAL"), "30s")); err != nil || c.PublishInterval < time.Second {
		errs = append(errs, fmt.Errorf("VENTVIGIL_PUBLISH_INTERVAL must be a duration of at least 1s"))
	}
	if c.TrustProxy, err = strconv.ParseBool(or(getenv("VENTVIGIL_TRUST_PROXY"), "false")); err != nil {
		errs = append(errs, fmt.Errorf("VENTVIGIL_TRUST_PROXY must be true or false"))
	}
	if err := c.LogLevel.UnmarshalText([]byte(or(getenv("VENTVIGIL_LOG_LEVEL"), "info"))); err != nil {
		errs = append(errs, fmt.Errorf("VENTVIGIL_LOG_LEVEL: %w", err))
	}
	return c, errors.Join(errs...)
}

func or(v, def string) string {
	if v == "" {
		return def
	}
	return v
}
