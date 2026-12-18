package service

import (
	"net/http"
	"strings"
)

var upstreamModelNotFoundKeywords = []string{"model not found", "unknown model", "not found"}

func isUpstreamModelNotFoundError(statusCode int, body []byte) bool {
	if statusCode != http.StatusNotFound {
		return false
	}
	normalized := normalizeModelNotFoundBody(body)
	if normalized == "" || !strings.Contains(normalized, "model") {
		return false
	}
	return containsModelNotFoundKeyword(normalized)
}

func isModelNotFoundError(statusCode int, body []byte) bool {
	return isUpstreamModelNotFoundError(statusCode, body) || statusCode == http.StatusNotFound
}

// openAICodexPlanGatedModelPhrase matches the deterministic Codex 400 returned
// when a ChatGPT OAuth account's plan cannot serve the requested model, e.g.
// {"detail":"The 'gpt-5.6-sol' model is not supported when using Codex with a ChatGPT account."}
// The phrase is compared against the normalized body (lowercased, "_"/"-"
// folded to spaces), so it also matches the same message embedded in
// error.message-style payloads.
const openAICodexPlanGatedModelPhrase = "model is not supported when using codex"

// isOpenAICodexPlanGatedModelError reports whether the upstream response is the
// deterministic Codex rejection of a plan-gated model on a ChatGPT account.
// Unlike transient failures, retrying the same account cannot succeed until the
// account's plan changes, so callers should treat it like model-not-found and
// cool the (account, model) pair down instead of re-selecting the account.
func isOpenAICodexPlanGatedModelError(statusCode int, body []byte) bool {
	if statusCode != http.StatusBadRequest {
		return false
	}
	normalized := normalizeModelNotFoundBody(body)
	if normalized == "" {
		return false
	}
	return strings.Contains(normalized, openAICodexPlanGatedModelPhrase)
}

const bedrockModelInvalidPhrase = "model identifier is invalid"

// isBedrockModelInvalidError matches the AWS Bedrock 400 returned when
// a region does not support the requested model, e.g.
// {"message":"The provided model identifier is invalid."}
// This is a permanent condition for that (region, model) pair — not transient.
func isBedrockModelInvalidError(statusCode int, body []byte) bool {
	if statusCode != http.StatusBadRequest {
		return false
	}
	normalized := normalizeModelNotFoundBody(body)
	if normalized == "" {
		return false
	}
	return strings.Contains(normalized, bedrockModelInvalidPhrase)
}

// isBedrockOperationNotAllowedError matches the Claude-Platform-on-AWS / Bedrock
// Mantle 400 returned when the account's key is not entitled to the requested
// model in its region, e.g. {"message":"Operation not allowed"}.
// Permanence matches bedrockModelInvalidPhrase: retrying the same
// (account, model) pair cannot succeed — only another region's account can.
//
// The phrase is generic enough that a third-party relay could emit it for
// unrelated reasons, so matching is restricted to AWS-backed accounts.
func isBedrockOperationNotAllowedError(account *Account, statusCode int, body []byte) bool {
	if account == nil || statusCode != http.StatusBadRequest {
		return false
	}
	if !account.IsBedrock() && !account.IsOpenAIBedrockMantle() {
		return false
	}
	// Whole-message match only (upstream 23ac69a02): Bedrock 400 ValidationException
	// echoes request field names into its message, so a substring match would let
	// request content trigger a model cooldown + failover.
	return isBedrockAccountBlockedMessage(extractUpstreamErrorMessage(body))
}

func containsModelNotFoundKeyword(normalizedBody string) bool {
	if normalizedBody == "" {
		return false
	}
	for _, keyword := range upstreamModelNotFoundKeywords {
		if strings.Contains(normalizedBody, keyword) {
			return true
		}
	}
	return false
}

func normalizeModelNotFoundBody(body []byte) string {
	if len(body) == 0 {
		return ""
	}
	normalized := strings.ToLower(string(body))
	normalized = strings.NewReplacer("_", " ", "-", " ", "\n", " ", "\r", " ", "\t", " ").Replace(normalized)
	return strings.Join(strings.Fields(normalized), " ")
}
