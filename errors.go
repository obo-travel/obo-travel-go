package obotravel

import (
	"context"
	"encoding/json"
	"fmt"
	"strconv"
	"strings"
	"time"
)

// Tool error codes the server documents. A code this package does not know
// still arrives as a *ToolError with that code.
const (
	CodeInvalidInput         = "INVALID_INPUT"
	CodeInvalidDates         = "INVALID_DATES"
	CodeInvalidOccupancy     = "INVALID_OCCUPANCY"
	CodeDestinationNotFound  = "DESTINATION_NOT_FOUND"
	CodeDestinationAmbiguous = "DESTINATION_AMBIGUOUS"
	CodeHotelNotFound        = "HOTEL_NOT_FOUND"
	CodeUnsupportedCurrency  = "UNSUPPORTED_CURRENCY"

	CodeNoAvailability     = "NO_AVAILABILITY"
	CodeUpstreamTimeout    = "UPSTREAM_TIMEOUT"
	CodeUpstreamError      = "UPSTREAM_ERROR"
	CodeRateLimited        = "RATE_LIMITED"
	CodeOfferExpired       = "OFFER_EXPIRED"
	CodePriceChanged       = "PRICE_CHANGED"
	CodeToolBudgetExceeded = "TOOL_BUDGET_EXCEEDED"
	CodeInternal           = "INTERNAL"
	CodeOfferNotAvailable  = "OFFER_NOT_AVAILABLE"

	// CodeUnknownError is used when a tool error carries no code at all.
	CodeUnknownError = "UNKNOWN_ERROR"
)

// Codes this package gives to a *TransportError. CodeRateLimited is used
// there too, for a limit hit on a method other than tools/call.
const (
	CodeInvalidAPIKey    = "INVALID_API_KEY"
	CodeUnavailable      = "UNAVAILABLE"
	CodeTimeout          = "TIMEOUT"
	CodeCanceled         = "CANCELED"
	CodeNetworkError     = "NETWORK_ERROR"
	CodeRedirect         = "REDIRECT"
	CodeResponseTooLarge = "RESPONSE_TOO_LARGE"
	CodeInvalidResponse  = "INVALID_RESPONSE"
	CodeHTTPError        = "HTTP_ERROR"
	CodeRPCError         = "RPC_ERROR"
	CodeInvalidArguments = "INVALID_ARGUMENTS"
)

var retryableToolCodes = map[string]bool{
	CodeNoAvailability:     true,
	CodeUpstreamTimeout:    true,
	CodeUpstreamError:      true,
	CodeRateLimited:        true,
	CodeOfferExpired:       true,
	CodePriceChanged:       true,
	CodeToolBudgetExceeded: true,
	CodeInternal:           true,
	CodeOfferNotAvailable:  true,
}

// IsRetryableCode reports whether a documented tool error code usually means
// a later call may succeed. Unknown codes report false.
func IsRetryableCode(code string) bool {
	return retryableToolCodes[code]
}

// ToolError is returned when a tool answers with isError true.
//
// Retryable is the flag the server sent; when it sent none, it is taken from
// the documented code. Nothing in this package calls again by itself: when an
// error is retryable, you decide whether and when to call again.
type ToolError struct {
	Code            string
	Message         string
	Retryable       bool
	SuggestedAction string
	Details         map[string]any
	CorrelationID   string
	// RetryAfter is the wait the server asked for, or 0 when it sent none.
	RetryAfter time.Duration
}

func (e *ToolError) Error() string {
	return "obotravel: tool error " + e.Code + ": " + e.Message
}

// TransportError is an HTTP, network, JSON or JSON-RPC level failure.
//
// Its text is fixed by this package and never repeats what the network
// layer said, so it cannot carry request details such as the key header.
type TransportError struct {
	Code    string
	Message string
	// Status is the HTTP status, or 0 when there was no response.
	Status int
	// RPCCode is the JSON-RPC error code, or 0 when the server sent none.
	RPCCode   int
	Retryable bool
	// RetryAfter is the wait the server asked for, or 0 when it sent none.
	RetryAfter time.Duration
}

func (e *TransportError) Error() string {
	return "obotravel: " + e.Code + ": " + e.Message
}

// Is lets errors.Is match a timeout with context.DeadlineExceeded and a
// cancelled call with context.Canceled.
func (e *TransportError) Is(target error) bool {
	switch target {
	case context.DeadlineExceeded:
		return e.Code == CodeTimeout
	case context.Canceled:
		return e.Code == CodeCanceled
	}
	return false
}

// seconds reads a whole number of seconds from a JSON number or a numeric
// string (as in a Retry-After header). It returns 0 for anything else.
func seconds(v any) time.Duration {
	switch x := v.(type) {
	case float64:
		if x >= 0 && x < 1e9 {
			return time.Duration(int64(x)) * time.Second
		}
	case json.Number:
		if f, err := x.Float64(); err == nil {
			return seconds(f)
		}
	case string:
		if n, err := strconv.Atoi(strings.TrimSpace(x)); err == nil && n >= 0 {
			return time.Duration(n) * time.Second
		}
	}
	return 0
}

func firstDuration(values ...time.Duration) time.Duration {
	for _, v := range values {
		if v > 0 {
			return v
		}
	}
	return 0
}

// toolErrorFrom builds a *ToolError from structuredContent.error. A missing
// or unknown code still gives a *ToolError.
func toolErrorFrom(raw any, correlationID, retryAfterHeader string) *ToolError {
	e, _ := raw.(map[string]any)
	code, _ := e["code"].(string)
	if code == "" {
		code = CodeUnknownError
	}
	message, _ := e["message"].(string)
	if message == "" {
		message = "the tool returned an error"
	}
	details, _ := e["details"].(map[string]any)
	if details == nil {
		details = map[string]any{}
	}
	retryable, ok := e["retryable"].(bool)
	if !ok {
		retryable = IsRetryableCode(code)
	}
	action, _ := e["suggested_action"].(string)
	return &ToolError{
		Code:            code,
		Message:         message,
		Retryable:       retryable,
		SuggestedAction: action,
		Details:         details,
		CorrelationID:   correlationID,
		RetryAfter:      firstDuration(seconds(details["retry_after_seconds"]), seconds(retryAfterHeader)),
	}
}

// rpcError maps a JSON-RPC error object. status is 0 for an HTTP 200 answer.
func rpcError(e map[string]any, status int, retryAfterHeader string) *TransportError {
	rpcCode := 0
	if f, ok := e["code"].(float64); ok {
		rpcCode = int(f)
	}
	message, _ := e["message"].(string)
	if message == "" {
		message = "JSON-RPC error"
	}
	data, _ := e["data"].(map[string]any)
	retryAfter := firstDuration(seconds(data["retry_after_seconds"]), seconds(retryAfterHeader))
	code, _ := data["code"].(string)
	if code == CodeRateLimited {
		return &TransportError{Code: CodeRateLimited, Message: message, Status: status, RPCCode: rpcCode, Retryable: true, RetryAfter: retryAfter}
	}
	if code == "" {
		code = CodeRPCError
	}
	return &TransportError{Code: code, Message: message, Status: status, RPCCode: rpcCode, Retryable: status >= 500, RetryAfter: retryAfter}
}

// httpError maps a non 2xx answer. A body counts as a JSON-RPC error only
// when it has a "jsonrpc" member or an integer error code.
func httpError(status int, body []byte, retryAfterHeader string) *TransportError {
	retryAfter := seconds(retryAfterHeader)
	if status == 401 {
		return &TransportError{Code: CodeInvalidAPIKey, Message: "the server did not accept the API key (HTTP 401)", Status: status}
	}
	var payload map[string]any
	if json.Unmarshal(body, &payload) == nil {
		if e, ok := payload["error"].(map[string]any); ok {
			_, hasJSONRPC := payload["jsonrpc"]
			f, isNum := e["code"].(float64)
			if hasJSONRPC || (isNum && f == float64(int64(f))) {
				return rpcError(e, status, retryAfterHeader)
			}
		}
	}
	switch {
	case status == 503:
		return &TransportError{Code: CodeUnavailable, Message: "the server is unavailable (HTTP 503)", Status: status, Retryable: true, RetryAfter: retryAfter}
	case status == 429:
		return &TransportError{Code: CodeRateLimited, Message: "too many requests (HTTP 429)", Status: status, Retryable: true, RetryAfter: retryAfter}
	}
	return &TransportError{
		Code:       CodeHTTPError,
		Message:    fmt.Sprintf("HTTP %d from the server", status),
		Status:     status,
		Retryable:  status >= 500,
		RetryAfter: retryAfter,
	}
}
