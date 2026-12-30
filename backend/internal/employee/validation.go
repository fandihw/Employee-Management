package employee

import (
	"regexp"
	"strings"
	"unicode/utf8"

	"employee-management/backend/internal/auth"
)

var uuidPattern = regexp.MustCompile(`^[0-9a-fA-F]{8}-[0-9a-fA-F]{4}-[0-9a-fA-F]{4}-[0-9a-fA-F]{4}-[0-9a-fA-F]{12}$`)

func isValidUUID(value string) bool {
	return uuidPattern.MatchString(value)
}

func validRole(value string) bool {
	switch auth.Role(value) {
	case auth.RoleKaryawan, auth.RoleManajer, auth.RoleAdminHR:
		return true
	default:
		return false
	}
}

// validAccountStatus adalah status yang boleh disimpan lewat manajemen akun.
// pending_activation tidak dibuat lagi karena tidak ada tautan aktivasi.
func validAccountStatus(value string) bool {
	return value == string(auth.StatusActive) || value == string(auth.StatusInactive)
}

func validListStatus(value string) bool {
	return value == string(auth.StatusActive) ||
		value == string(auth.StatusInactive) ||
		value == string(auth.StatusPendingActivation)
}

func normalizeOptionalString(value *string) *string {
	if value == nil {
		return nil
	}
	trimmed := strings.TrimSpace(*value)
	if trimmed == "" {
		return nil
	}
	return &trimmed
}

func normalizeOptionalUUID(value *string) (normalized *string, raw string, ok bool) {
	if value == nil {
		return nil, "", true
	}
	trimmed := strings.ToLower(strings.TrimSpace(*value))
	if trimmed == "" {
		return nil, "", true
	}
	if !isValidUUID(trimmed) {
		return nil, trimmed, false
	}
	return &trimmed, trimmed, true
}

func addField(fields map[string]string, key, message string) {
	if _, exists := fields[key]; !exists {
		fields[key] = message
	}
}

func runeCount(value string) int {
	return utf8.RuneCountInString(value)
}
