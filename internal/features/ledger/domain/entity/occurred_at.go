package ledger

import "time"

func ParseOccurredAt(value string) (time.Time, error) {
	if value == "" {
		return time.Time{}, ErrInvalidOccurredAt
	}

	parsed, err := time.Parse(time.RFC3339Nano, value)
	if err != nil {
		return time.Time{}, ErrInvalidOccurredAt
	}

	return parsed.UTC(), nil
}

func FormatOccurredAt(value time.Time) string {
	return value.UTC().Format(time.RFC3339Nano)
}
