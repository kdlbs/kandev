package routingerr

import "fmt"

// OpenCodeNativeQuotaErrorKind is normalized by the OpenCode adapter from an
// allowlisted structured retry notice, not from ordinary assistant text.
const OpenCodeNativeQuotaErrorKind = "opencode.native_quota_exhausted"

// OpenCodeSessionStoreFailureErrorKind is the adapter-owned kind for the exact
// captured OpenCode session/prompt storage-failure envelope.
const OpenCodeSessionStoreFailureErrorKind = "opencode.session_store_failure"

// structuredProviderCode maps only signals whose protocol/provider semantics
// are known. Generic internal RPC errors and API wrapper names are not auth.
func structuredProviderCode(in Input) (Code, string) {
	if in.ProviderID == providerOpenCodeACP && in.HTTPStatus == 429 && in.ErrorKind == OpenCodeNativeQuotaErrorKind {
		return CodeQuotaLimited, OpenCodeNativeQuotaErrorKind
	}
	if in.ProviderID == providerOpenCodeACP && in.ErrorKind == OpenCodeSessionStoreFailureErrorKind {
		return CodeAgentStorageUnavailable, OpenCodeSessionStoreFailureErrorKind
	}
	if in.HTTPStatus >= 400 && in.HTTPStatus <= 599 {
		code := httpStatusToCode(in.HTTPStatus)
		if code == "" {
			code = CodeUnknownProvider
		}
		return code, fmt.Sprintf("http.%d", in.HTTPStatus)
	}
	// ACP defines -32000 as Authentication required. This is not the JSON-RPC
	// internal-error code (-32603), and must never be interpreted as HTTP.
	if in.ACPCode == -32000 {
		return CodeAuthRequired, "acp.authentication_required"
	}
	if in.ProviderID == providerOpenCodeACP && in.ErrorKind == "ProviderAuthError" {
		return CodeAuthRequired, "opencode.kind.provider_auth"
	}
	// Error kinds are adapter/provider namespaced. Do not interpret an opaque
	// ProviderCode or another provider's identically named kind as this API.
	if in.ProviderID == providerClaudeACP {
		switch in.ErrorKind {
		case "authentication_error":
			return CodeAuthRequired, "anthropic.kind.authentication"
		case errKindRateLimitError:
			return CodeRateLimited, "anthropic.kind.rate_limit"
		case "overloaded_error":
			return CodeProviderOverloaded, "anthropic.kind.overloaded"
		case "api_error":
			return CodeProviderUnavailable, "anthropic.kind.api"
		}
	}
	return "", ""
}
