package team

import (
	"fmt"
	"regexp"
	"strings"
	"unicode/utf8"
)

var uuidPattern = regexp.MustCompile(`^[0-9a-fA-F]{8}-[0-9a-fA-F]{4}-[0-9a-fA-F]{4}-[0-9a-fA-F]{4}-[0-9a-fA-F]{12}$`)

func isValidUUID(value string) bool {
	return uuidPattern.MatchString(value)
}

func normalizeInput(input Input) (normalizedInput, map[string]string) {
	fields := make(map[string]string)
	var normalized normalizedInput

	name := strings.TrimSpace(input.Name)
	if name == "" {
		fields["name"] = "Nama tim wajib diisi."
	} else if utf8.RuneCountInString(name) > maxNameLength {
		fields["name"] = fmt.Sprintf("Nama tim maksimal %d karakter.", maxNameLength)
	}
	normalized.Name = name

	if input.Description != nil {
		description := strings.TrimSpace(*input.Description)
		if description != "" {
			if utf8.RuneCountInString(description) > maxDescriptionLength {
				fields["description"] = fmt.Sprintf("Deskripsi maksimal %d karakter.", maxDescriptionLength)
			} else {
				normalized.Description = &description
			}
		}
	}

	return normalized, fields
}

func addField(fields map[string]string, key, message string) {
	if _, exists := fields[key]; !exists {
		fields[key] = message
	}
}

func runeCount(value string) int {
	return utf8.RuneCountInString(value)
}
