// Package mockmcp is an in-repo mock of the OBO Travel MCP server, for the
// tests and runnable examples of this module.
//
// It listens on 127.0.0.1 through net/http/httptest and answers from the
// invented fixtures in the testdata folder at the root of the module. Every
// request is recorded, so tests can count calls and read headers. It never
// contacts anything else.
package mockmcp

import (
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"sync"
)

// Mode selects how the server answers.
type Mode string

// The modes of the mock.
const (
	// OK answers from the fixtures.
	OK Mode = "ok"
	// RateLimited answers tools/call with a RATE_LIMITED tool error and a
	// Retry-After header; other methods (but ping) get JSON-RPC error -32000.
	RateLimited Mode = "rate_limited"
	// ToolError answers tools/call with a tool error of the code set by SetError.
	ToolError Mode = "tool_error"
	// Unavailable answers HTTP 503 with a plain JSON body and Retry-After.
	Unavailable Mode = "http503"
	// Unauthorized answers HTTP 401, as for a key the server does not accept.
	Unauthorized Mode = "http401"
	// Malformed answers HTTP 200 with a body that is not JSON.
	Malformed Mode = "malformed"
	// ParseError answers HTTP 400 with JSON-RPC error -32700.
	ParseError Mode = "http400"
	// Redirect answers HTTP 302 to /elsewhere on the same server.
	Redirect Mode = "redirect"
	// Oversized answers HTTP 200 with a body over 8 MB and no Content-Length.
	Oversized Mode = "oversized"
	// Accepted answers every message with HTTP 202 and no body, as the
	// server does for a notification.
	Accepted Mode = "accepted"
)

// ToolNames are the tools the mock answers.
var ToolNames = []string{
	"search_destinations", "search_hotels", "get_hotel_details", "get_hotel_offers",
	"get_offer_policies", "get_price_calendar", "find_deals", "plan_trips",
	"get_trip_ideas", "list_brand_hotels", "compare_hotels", "search_flexible_dates",
	"find_cheapest_weekends", "get_booking_link",
}

var retryable = map[string]bool{
	"NO_AVAILABILITY": true, "UPSTREAM_TIMEOUT": true, "UPSTREAM_ERROR": true,
	"RATE_LIMITED": true, "OFFER_EXPIRED": true, "PRICE_CHANGED": true,
	"TOOL_BUDGET_EXCEEDED": true, "INTERNAL": true,
}

// Request is one recorded request.
type Request struct {
	Path   string
	Header http.Header
	Body   map[string]any
}

// Server is the mock. Create it with Start and stop it with Close.
type Server struct {
	*httptest.Server
	mu           sync.Mutex
	mode         Mode
	errorCode    string
	errorDetails map[string]any
	requests     []Request
}

// TestdataDir is the folder of the fixtures.
func TestdataDir() string {
	_, file, _, _ := runtime.Caller(0)
	return filepath.Join(filepath.Dir(file), "..", "..", "testdata")
}

// Fixture returns the bytes of testdata/<name>.json.
func Fixture(name string) ([]byte, error) {
	return os.ReadFile(filepath.Join(TestdataDir(), name+".json"))
}

// Start starts a mock in OK mode.
func Start() *Server {
	s := &Server{mode: OK, errorCode: "INVALID_INPUT"}
	s.Server = httptest.NewServer(http.HandlerFunc(s.handle))
	return s
}

// MCPURL is the endpoint to give the client.
func (s *Server) MCPURL() string { return s.URL + "/mcp" }

// SetMode changes how the server answers.
func (s *Server) SetMode(m Mode) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.mode = m
}

// SetError sets the code and details of the ToolError mode.
func (s *Server) SetError(code string, details map[string]any) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.errorCode = code
	s.errorDetails = details
}

// Requests returns a copy of the recorded requests, in order.
func (s *Server) Requests() []Request {
	s.mu.Lock()
	defer s.mu.Unlock()
	return slices.Clone(s.requests)
}

// Reset clears the recorded requests and returns to OK mode.
func (s *Server) Reset() {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.mode = OK
	s.errorCode = "INVALID_INPUT"
	s.errorDetails = nil
	s.requests = nil
}

func (s *Server) state() (Mode, string, map[string]any) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.mode, s.errorCode, s.errorDetails
}

func writeJSON(w http.ResponseWriter, status int, payload any, header map[string]string) {
	body, _ := json.Marshal(payload)
	w.Header().Set("Content-Type", "application/json")
	for k, v := range header {
		w.Header().Set(k, v)
	}
	w.Header().Set("Content-Length", fmt.Sprint(len(body)))
	w.WriteHeader(status)
	_, _ = w.Write(body)
}

func (s *Server) handle(w http.ResponseWriter, r *http.Request) {
	raw, _ := io.ReadAll(io.LimitReader(r.Body, 1<<20))
	var body map[string]any
	parseErr := json.Unmarshal(raw, &body)
	s.mu.Lock()
	s.requests = append(s.requests, Request{Path: r.URL.Path, Header: r.Header.Clone(), Body: body})
	s.mu.Unlock()

	mode, code, details := s.state()
	if r.Method != http.MethodPost {
		w.WriteHeader(http.StatusMethodNotAllowed)
		return
	}
	if r.URL.Path != "/mcp" {
		w.WriteHeader(http.StatusNotFound)
		return
	}
	switch mode {
	case Redirect:
		http.Redirect(w, r, "/elsewhere", http.StatusFound)
		return
	case Unavailable:
		writeJSON(w, 503, map[string]any{"error": map[string]any{"code": "UNAVAILABLE", "message": "Down for maintenance."}}, map[string]string{"Retry-After": "90"})
		return
	case Unauthorized:
		writeJSON(w, 401, map[string]any{"error": map[string]any{"code": "INVALID_API_KEY", "message": "Unknown key."}}, nil)
		return
	case ParseError:
		writeJSON(w, 400, rpcErr(nil, -32700, "Parse error", nil), nil)
		return
	case Accepted:
		w.WriteHeader(http.StatusAccepted)
		return
	}
	if parseErr != nil || body == nil {
		writeJSON(w, 400, rpcErr(nil, -32700, "Parse error", nil), nil)
		return
	}
	method, _ := body["method"].(string)
	if method == "" {
		writeJSON(w, 400, rpcErr(nil, -32600, "Invalid Request", nil), nil)
		return
	}
	id, hasID := body["id"]
	if !hasID {
		w.WriteHeader(http.StatusAccepted)
		return
	}
	switch mode {
	case Malformed:
		w.Header().Set("Content-Type", "application/json")
		_, _ = io.WriteString(w, "{this is not json")
		return
	case Oversized:
		w.Header().Set("Content-Type", "application/json")
		chunk := []byte(strings.Repeat(" ", 64<<10))
		for sent := 0; sent < 8<<20+4096; sent += len(chunk) {
			if _, err := w.Write(chunk); err != nil {
				return
			}
		}
		return
	}
	params, _ := body["params"].(map[string]any)
	if mode == RateLimited && method != "tools/call" && method != "ping" {
		writeJSON(w, 200, rpcErr(id, -32000, "Rate limit reached.", map[string]any{"code": "RATE_LIMITED", "retry_after_seconds": 42}), nil)
		return
	}
	switch method {
	case "initialize":
		asked, _ := params["protocolVersion"].(string)
		if !slices.Contains([]string{"2025-06-18", "2025-03-26", "2024-11-05"}, asked) {
			asked = "2025-06-18"
		}
		writeJSON(w, 200, rpcResult(id, map[string]any{
			"protocolVersion": asked,
			"capabilities":    map[string]any{"tools": map[string]any{}},
			"serverInfo":      map[string]any{"name": "obo-travel-mock", "version": "0.0.0"},
			"instructions":    "Mock server for tests. Read only.",
		}), nil)
	case "ping":
		writeJSON(w, 200, rpcResult(id, map[string]any{}), nil)
	case "tools/list":
		data, _ := Fixture("tools_list")
		writeJSON(w, 200, rpcResult(id, json.RawMessage(data)), nil)
	case "tools/call":
		s.toolsCall(w, id, params, mode, code, details)
	default:
		writeJSON(w, 200, rpcErr(id, -32601, "Method not found", nil), nil)
	}
}

func rpcErr(id any, code int, message string, data any) map[string]any {
	e := map[string]any{"code": code, "message": message}
	if data != nil {
		e["data"] = data
	}
	return map[string]any{"jsonrpc": "2.0", "id": id, "error": e}
}

func rpcResult(id any, result any) map[string]any {
	return map[string]any{"jsonrpc": "2.0", "id": id, "result": result}
}

func toolError(w http.ResponseWriter, id any, code string, details map[string]any, header map[string]string) {
	if details == nil {
		details = map[string]any{}
	}
	e := map[string]any{
		"code":             code,
		"message":          "Mock tool error " + code + ".",
		"retryable":        retryable[code],
		"suggested_action": "Mock suggested action.",
		"details":          details,
	}
	text, _ := json.Marshal(map[string]any{"error": e})
	writeJSON(w, 200, rpcResult(id, map[string]any{
		"content":           []any{map[string]any{"type": "text", "text": string(text)}},
		"structuredContent": map[string]any{"error": e},
		"isError":           true,
		"_meta":             map[string]any{"correlation_id": "corr_mock_error"},
	}), header)
}

func (s *Server) toolsCall(w http.ResponseWriter, id any, params map[string]any, mode Mode, code string, details map[string]any) {
	switch mode {
	case RateLimited:
		toolError(w, id, "RATE_LIMITED", map[string]any{"retry_after_seconds": 30}, map[string]string{"Retry-After": "30"})
		return
	case ToolError:
		toolError(w, id, code, details, nil)
		return
	}
	name, _ := params["name"].(string)
	if !slices.Contains(ToolNames, name) {
		toolError(w, id, "INVALID_INPUT", map[string]any{"tool": name}, nil)
		return
	}
	data, err := Fixture(name)
	if err != nil {
		toolError(w, id, "INTERNAL", nil, nil)
		return
	}
	writeJSON(w, 200, rpcResult(id, map[string]any{
		"content":           []any{map[string]any{"type": "text", "text": string(data)}},
		"structuredContent": json.RawMessage(data),
		"isError":           false,
		"_meta":             map[string]any{"correlation_id": "corr_mock_0001"},
	}), nil)
}
