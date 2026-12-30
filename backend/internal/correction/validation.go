package correction

import (
	"regexp"
	"strings"
	"time"
)

var (
	datePattern = regexp.MustCompile(`^\d{4}-\d{2}-\d{2}$`)
	uuidPattern = regexp.MustCompile(`^[0-9a-fA-F]{8}-[0-9a-fA-F]{4}-[0-9a-fA-F]{4}-[0-9a-fA-F]{4}-[0-9a-fA-F]{12}$`)
)

func validDate(value string) bool {
	if !datePattern.MatchString(value) {
		return false
	}
	parsed, err := time.Parse(dateLayout, value)
	return err == nil && parsed.Year() >= 1
}

func isValidUUID(value string) bool {
	return uuidPattern.MatchString(value)
}

func validProblemType(value string) bool {
	switch value {
	case ProblemForgotCheckIn, ProblemForgotCheckOut, ProblemWrongTime, ProblemOther:
		return true
	default:
		return false
	}
}

func validDecision(value string) bool {
	return value == DecisionApprove || value == DecisionReject
}

func normalizeDecision(value string) string {
	return strings.ToLower(strings.TrimSpace(value))
}

func runeCount(value string) int {
	return len([]rune(value))
}
