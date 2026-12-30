package attendance

import (
	"regexp"
	"strings"
)

var uuidPattern = regexp.MustCompile(`^[0-9a-fA-F]{8}-[0-9a-fA-F]{4}-[0-9a-fA-F]{4}-[0-9a-fA-F]{4}-[0-9a-fA-F]{12}$`)

func isValidUUID(value string) bool {
	return uuidPattern.MatchString(value)
}

func validAuditAction(value string) bool {
	return value == AuditActionManual || value == AuditActionRequest
}

func normalizeDecisionValue(value string) string {
	return strings.ToLower(strings.TrimSpace(value))
}

func runeCount(value string) int {
	return len([]rune(value))
}
