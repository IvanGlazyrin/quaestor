package laravelgo

import (
	"encoding/json"
	"strings"
)

func jsonString(v any) string {
	b, err := json.Marshal(v)
	if err != nil {
		return ""
	}
	return string(b)
}

// joinComma joins SQL fragments with ", ".
func joinComma(parts []string) string {
	return strings.Join(parts, ", ")
}

// (removed unused jsonBytes)
