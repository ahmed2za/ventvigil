package domain

import "math"

type Metric string

const (
	CO2         Metric = "co2"
	PM25        Metric = "pm25"
	Temperature Metric = "temperature"
	Humidity    Metric = "humidity"
	// Offline is not a measured metric; it names the device-offline alert.
	Offline Metric = "offline"
)

// Level orders ratings by severity, so callers can compare them.
type Level int

const (
	LevelGood Level = iota
	LevelFair
	LevelPoor
	LevelBad
)

func (l Level) String() string {
	return [...]string{"good", "fair", "poor", "bad"}[l]
}

type Rating struct {
	Level Level
	Label string
}

// Rate places a value in its band. CO2 bands follow common ventilation
// guidance; PM2.5 uses the US EPA AQI breakpoints as revised in 2024.
func Rate(m Metric, v float64) Rating {
	switch m {
	case CO2:
		switch {
		case v <= 800:
			return Rating{LevelGood, "good"}
		case v <= 1000:
			return Rating{LevelFair, "fair"}
		case v <= 1400:
			return Rating{LevelPoor, "poor"}
		default:
			return Rating{LevelBad, "bad"}
		}
	case PM25:
		// The EPA truncates PM2.5 to one decimal before applying breakpoints;
		// comparing tenths as integers also avoids float edge cases.
		tenths := math.Floor(v * 10)
		switch {
		case tenths <= 90:
			return Rating{LevelGood, "good"}
		case tenths <= 354:
			return Rating{LevelFair, "moderate"}
		case tenths <= 554:
			return Rating{LevelPoor, "unhealthy for sensitive groups"}
		default:
			return Rating{LevelBad, "unhealthy"}
		}
	case Temperature:
		return comfort(v, 20, 26, "too cold", "too warm")
	case Humidity:
		return comfort(v, 30, 60, "too dry", "too humid")
	}
	return Rating{LevelGood, "unknown"}
}

func comfort(v, low, high float64, lowLabel, highLabel string) Rating {
	switch {
	case v < low:
		return Rating{LevelFair, lowLabel}
	case v > high:
		return Rating{LevelFair, highLabel}
	}
	return Rating{LevelGood, "comfortable"}
}
