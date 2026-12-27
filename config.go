package main

import (
	"fmt"
	"os"
	"strings"
	"time"
)

func digestFrequencyFromEnv() (string, error) {
	frequency := strings.TrimSpace(os.Getenv("DIGEST_FREQUENCY"))
	switch frequency {
	case "daily", "weekly", "monthly":
		return frequency, nil
	default:
		return "", fmt.Errorf("DIGEST_FREQUENCY must be daily, weekly, or monthly")
	}
}

func digestFrequencyLookback(frequency string) (time.Duration, error) {
	switch frequency {
	case "daily":
		return 24 * time.Hour, nil
	case "weekly":
		return 7 * 24 * time.Hour, nil
	case "monthly":
		return 30 * 24 * time.Hour, nil
	default:
		return 0, fmt.Errorf("unsupported digest frequency %q", frequency)
	}
}

func digestMessageType(frequency string) (string, error) {
	switch frequency {
	case "daily":
		return "daily_digest", nil
	case "weekly":
		return "weekly_digest", nil
	case "monthly":
		return "monthly_digest", nil
	default:
		return "", fmt.Errorf("unsupported digest frequency %q", frequency)
	}
}
