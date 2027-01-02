package auth

import "strings"

const maxEmailLen = 254

func normalizeEmail(email string) string {
	return strings.ToLower(strings.TrimSpace(email))
}
