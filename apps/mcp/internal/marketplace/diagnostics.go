package marketplace

import (
	"encoding/json"
	"errors"
	"strings"
)

// Keep the upstream error body out of logs, tool errors and analytics.
// The operation is an internal constant, never the caller's search string.
type requestFailure struct {
	cause     error
	operation string
	status    int
	graphCode int
	cooldown  bool
	reused    *bool
}

func (e *requestFailure) Error() string { return e.cause.Error() }
func (e *requestFailure) Unwrap() error { return e.cause }

// FailureMetrics only includes data from the failing operation. Coalesced
// tools can share a failure, so count actual requests in facebook_request logs.
func FailureMetrics(err error) map[string]any {
	props := map[string]any{}
	var source *SourceError
	if errors.As(err, &source) && source.RetryAfterSeconds > 0 {
		props["retry_after_seconds"] = source.RetryAfterSeconds
	}
	var f *requestFailure
	if errors.As(err, &f) {
		props["upstream_operation"] = f.operation
		props["cooldown_hit"] = f.cooldown
		if f.status > 0 {
			props["upstream_http_status"] = f.status
		}
		if f.graphCode > 0 {
			props["graphql_error_code"] = f.graphCode
		}
		if f.reused != nil {
			props["connection_reused"] = *f.reused
		}
	}
	return props
}

// Prefer the code from the specific error that signaled throttling over
// unrelated errors in the same response. Other error types keep their code.
func graphFailure(record object) (code int, throttled bool) {
	entries := array(record["errors"])
	if e := record["error"]; e != nil {
		entries = append(entries, e)
	}
	for _, raw := range entries {
		e, _ := raw.(object)
		value := e["code"]
		if value == nil {
			value = get(e, "extensions", "code")
		}
		var current int
		if n := number(value); n != nil && *n > 0 && *n <= 999999999 && float64(int(*n)) == *n {
			current = int(*n)
		}
		if code == 0 {
			code = current
		}
		b, _ := json.Marshal(raw)
		message := strings.ToLower(string(b))
		// 1675004 was observed with "Rate limit exceeded" in the Railway probe.
		if current == 1675004 || strings.Contains(message, "rate limit") || strings.Contains(message, "too many requests") || strings.Contains(message, "temporarily blocked") {
			return current, true
		}
	}
	return code, false
}
