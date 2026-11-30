package websession

import "strings"

const (
	codexCyberPolicyErrorCode        = "cyber_policy"
	codexCyberPolicyFallbackText     = "This request has been flagged for possible cybersecurity risk."
	codexCyberPolicyMessageFragment  = "flagged for possible cybersecurity risk"
	codexCyberPolicySessionBlockedEN = "this session is blocked by cyber-security policy, please start a new session"
	codexCyberPolicySessionBlockedZH = "该会话已被网络安全策略屏蔽，请开启新会话"
	codexModelCapacityErrorCode      = "model_at_capacity"
	codexModelCapacityErrorFragment  = "selected model is at capacity"
)

func normalizeCodexErrorInfo(value string) string {
	normalized := strings.ToLower(strings.TrimSpace(value))
	normalized = strings.ReplaceAll(normalized, "-", "_")
	switch normalized {
	case "cyberpolicy":
		return codexCyberPolicyErrorCode
	default:
		return normalized
	}
}

func codexErrorInfo(record map[string]any) string {
	if len(record) == 0 {
		return ""
	}
	for _, key := range []string{"codex_error_info", "codexErrorInfo"} {
		if value := normalizeCodexErrorInfo(stringValue(record[key])); value != "" {
			return value
		}
	}
	for _, key := range []string{"error", "turn"} {
		if value := codexErrorInfo(decodeRawObject(record[key])); value != "" {
			return value
		}
	}
	return ""
}

func isCodexCyberPolicyError(record map[string]any) bool {
	return codexErrorInfo(record) == codexCyberPolicyErrorCode ||
		isCodexCyberPolicyMessage(codexErrorMessage(record))
}

func isCodexCyberPolicyMessage(message string) bool {
	lower := strings.ToLower(strings.TrimSpace(message))
	if lower == "" {
		return false
	}
	return strings.Contains(lower, codexCyberPolicyMessageFragment) ||
		strings.Contains(lower, codexCyberPolicySessionBlockedEN) ||
		strings.Contains(lower, codexCyberPolicySessionBlockedZH)
}

func isCodexModelCapacityError(code string, message string) bool {
	if normalizeCodexErrorInfo(code) == codexModelCapacityErrorCode {
		return true
	}
	return strings.Contains(strings.ToLower(strings.TrimSpace(message)), codexModelCapacityErrorFragment)
}

func codexErrorMessage(record map[string]any) string {
	if len(record) == 0 {
		return ""
	}
	if message := strings.TrimSpace(firstNonEmpty(
		stringValue(record["message"]),
		stringValue(record["additionalDetails"]),
		stringValue(record["additional_details"]),
	)); message != "" {
		return message
	}
	if errorRecord := decodeRawObject(record["error"]); len(errorRecord) > 0 {
		return codexErrorMessage(errorRecord)
	}
	return ""
}
