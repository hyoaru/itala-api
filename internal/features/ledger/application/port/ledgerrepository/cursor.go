package ledger

import (
	"encoding/base64"
	"encoding/json"
	"fmt"
)

func DecodeCursor(cursor string) (map[string]any, error) {
	decoded, err := base64.RawURLEncoding.DecodeString(cursor)
	if err != nil {
		return nil, fmt.Errorf("%w: decode base64: %v", ErrInvalidCursor, err)
	}

	var key map[string]any
	if err := json.Unmarshal(decoded, &key); err != nil {
		return nil, fmt.Errorf("%w: decode json: %v", ErrInvalidCursor, err)
	}

	pk, pkOK := key["PK"].(string)
	sk, skOK := key["SK"].(string)
	if !pkOK || pk == "" || !skOK || sk == "" {
		return nil, ErrInvalidCursor
	}

	return key, nil
}

func EncodeCursor(key map[string]any) (string, error) {
	encoded, err := json.Marshal(key)
	if err != nil {
		return "", fmt.Errorf("marshal cursor: %w", err)
	}

	return base64.RawURLEncoding.EncodeToString(encoded), nil
}
