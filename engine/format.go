package engine

import (
	"fmt"
	"strings"
	"time"
)

// FormatBytes formats a byte count into a human-readable IEC unit string (e.g. "1.4 GB").
func FormatBytes(b int64) string {
	if b < 0 {
		b = 0
	}
	const unit = 1024
	if b < unit {
		return fmt.Sprintf("%d B", b)
	}
	div, exp := int64(unit), 0
	for n := b / unit; n >= unit; n /= unit {
		div *= unit
		exp++
	}
	return fmt.Sprintf("%.1f %cB", float64(b)/float64(div), "KMGTPE"[exp])
}

// ParseSize parses human size strings like "100MB", "1.5GB", "512KB", or raw bytes.
func ParseSize(s string) (int64, error) {
	s = strings.TrimSpace(strings.ToUpper(s))
	if s == "" {
		return 0, fmt.Errorf("empty size")
	}
	suffixes := []struct {
		suffix string
		mult   float64
	}{
		{"TB", 1024 * 1024 * 1024 * 1024},
		{"GB", 1024 * 1024 * 1024},
		{"MB", 1024 * 1024},
		{"KB", 1024},
		{"B", 1},
	}
	for _, entry := range suffixes {
		if strings.HasSuffix(s, entry.suffix) {
			numStr := strings.TrimSpace(strings.TrimSuffix(s, entry.suffix))
			var val float64
			if _, err := fmt.Sscanf(numStr, "%f", &val); err != nil {
				return 0, fmt.Errorf("cannot parse number %q", numStr)
			}
			if val < 0 {
				return 0, fmt.Errorf("size cannot be negative")
			}
			return int64(val * entry.mult), nil
		}
	}
	var val int64
	if _, err := fmt.Sscanf(s, "%d", &val); err != nil {
		return 0, fmt.Errorf("cannot parse size %q", s)
	}
	if val < 0 {
		return 0, fmt.Errorf("size cannot be negative")
	}
	return val, nil
}

// ParseDuration parses day suffixes (e.g. "30d") or standard Go duration strings ("12h", "45m").
func ParseDuration(s string) (time.Duration, error) {
	s = strings.TrimSpace(strings.ToLower(s))
	if strings.HasSuffix(s, "d") {
		numStr := strings.TrimSuffix(s, "d")
		var days int
		if _, err := fmt.Sscanf(numStr, "%d", &days); err != nil {
			return 0, fmt.Errorf("cannot parse days %q", numStr)
		}
		if days < 0 {
			return 0, fmt.Errorf("duration cannot be negative")
		}
		return time.Duration(days) * 24 * time.Hour, nil
	}
	if strings.HasSuffix(s, "w") {
		numStr := strings.TrimSuffix(s, "w")
		var weeks int
		if _, err := fmt.Sscanf(numStr, "%d", &weeks); err != nil {
			return 0, fmt.Errorf("cannot parse weeks %q", numStr)
		}
		if weeks < 0 {
			return 0, fmt.Errorf("duration cannot be negative")
		}
		return time.Duration(weeks) * 7 * 24 * time.Hour, nil
	}
	return time.ParseDuration(s)
}

// FormatAge renders a timestamp as a concise relative age string.
func FormatAge(t time.Time) string {
	if t.IsZero() {
		return "unknown"
	}
	d := time.Since(t)
	if d < 0 {
		return "today"
	}
	days := int(d.Hours() / 24)
	switch {
	case days >= 365:
		return fmt.Sprintf("%dy ago", days/365)
	case days >= 1:
		return fmt.Sprintf("%dd ago", days)
	default:
		return "today"
	}
}

// FormatAgeCompact renders a compact age label for dense TUI columns.
func FormatAgeCompact(t time.Time) string {
	if t.IsZero() {
		return "  —  "
	}
	d := time.Since(t)
	if d < 0 {
		return "today"
	}
	days := int(d.Hours() / 24)
	switch {
	case days >= 365:
		return fmt.Sprintf("%dy", days/365)
	case days >= 1:
		return fmt.Sprintf("%dd", days)
	default:
		return "today"
	}
}
