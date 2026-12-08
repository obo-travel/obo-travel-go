package obotravel

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"strings"
	"sync/atomic"
	"time"
)

// DefaultBaseURL is the public MCP endpoint.
const DefaultBaseURL = "https://onebookingonline.com/mcp"

// DefaultSourceContext is sent by GetBookingLink unless changed with
// WithSourceContext or in the call.
const DefaultSourceContext = "github-go"

// DefaultTimeout is the time one call may take, from sending to the last byte.
const DefaultTimeout = 30 * time.Second

// DefaultMaxResponseBytes is the largest answer the client reads: 8 MB.
const DefaultMaxResponseBytes = 8 << 20

// ProtocolVersions are the MCP protocol versions the server speaks, newest first.
var ProtocolVersions = []string{"2025-06-18", "2025-03-26", "2024-11-05"}

// Client talks to the OBO Travel MCP server.
//
// Every method sends exactly one HTTP request: nothing is sent twice, nothing
// waits, nothing loops over dates or pages. A Client is safe for concurrent
// use. It never prints its key: String, GoString and Format show only whether
// one is set.
type Client struct {
	baseURL          string
	userAgent        string
	sourceContext    string
	maxResponseBytes int64
	timeout          time.Duration
	httpClient       *http.Client
	// The key is held in a closure: fmt prints a func as an address only,
	// so even a copied Client value (whose unexported fields fmt prints)
	// never shows it.
	key    func() string
	nextID *atomic.Int64
}

type settings struct {
	baseURL          string
	apiKey           string
	httpClient       *http.Client
	timeout          time.Duration
	userAgent        string
	sourceContext    string
	maxResponseBytes int64
}

// Option changes one setting of New.
type Option func(*settings)

// WithBaseURL sets the MCP endpoint. Default DefaultBaseURL.
func WithBaseURL(u string) Option { return func(s *settings) { s.baseURL = u } }

// WithAPIKey sets the optional personal key, sent as the X-OBO-Key header.
// New refuses it when the base URL is plain http to a host other than
// localhost, 127.0.0.1 or ::1. An empty string means no key.
func WithAPIKey(key string) Option { return func(s *settings) { s.apiKey = key } }

// WithHTTPClient sets the http.Client to start from. The Client keeps its own
// copy, with redirects switched off and the timeout of WithTimeout. Its
// Transport and cookie Jar are used as they are: a RoundTripper that follows
// redirects itself, logs headers or uses a proxy still does so.
func WithHTTPClient(c *http.Client) Option { return func(s *settings) { s.httpClient = c } }

// WithTimeout sets the time one call may take. Default 30 seconds; it must be
// positive. A deadline on the context of a call applies as well.
func WithTimeout(d time.Duration) Option { return func(s *settings) { s.timeout = d } }

// WithUserAgent sets the User-Agent header. Default "obo-travel-go/<Version>".
func WithUserAgent(ua string) Option { return func(s *settings) { s.userAgent = ua } }

// WithSourceContext sets what GetBookingLink sends as source_context when the
// call does not say. Default "github-go"; an empty string sends none.
func WithSourceContext(sc string) Option { return func(s *settings) { s.sourceContext = sc } }

// WithMaxResponseBytes sets the largest answer the client reads. Default
// 8 MB; it must be positive.
func WithMaxResponseBytes(n int64) Option { return func(s *settings) { s.maxResponseBytes = n } }

func isLoopback(host string) bool {
	switch host {
	case "localhost", "127.0.0.1", "::1":
		return true
	}
	return false
}

// New returns a Client. Its errors never contain the key.
func New(opts ...Option) (*Client, error) {
	s := settings{
		baseURL:          DefaultBaseURL,
		timeout:          DefaultTimeout,
		userAgent:        "obo-travel-go/" + Version,
		sourceContext:    DefaultSourceContext,
		maxResponseBytes: DefaultMaxResponseBytes,
	}
	for _, opt := range opts {
		opt(&s)
	}
	u, err := url.Parse(s.baseURL)
	if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" {
		return nil, errors.New("obotravel: the base URL must be an http or https URL")
	}
	if s.apiKey != "" && u.Scheme == "http" && !isLoopback(u.Hostname()) {
		return nil, errors.New("obotravel: an API key needs an https base URL (plain http is allowed only for localhost, 127.0.0.1 and ::1)")
	}
	if s.timeout <= 0 {
		return nil, errors.New("obotravel: the timeout must be positive")
	}
	if s.maxResponseBytes <= 0 {
		return nil, errors.New("obotravel: the response size cap must be positive")
	}
	var hc http.Client
	if s.httpClient != nil {
		hc = *s.httpClient
	}
	// A 3xx comes back as the answer and is turned into an error below, so
	// the key header is never sent to another address.
	hc.CheckRedirect = func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }
	hc.Timeout = s.timeout
	c := &Client{
		baseURL:          s.baseURL,
		userAgent:        s.userAgent,
		sourceContext:    s.sourceContext,
		maxResponseBytes: s.maxResponseBytes,
		timeout:          s.timeout,
		httpClient:       &hc,
		nextID:           new(atomic.Int64),
	}
	if s.apiKey != "" {
		apiKey := s.apiKey
		c.key = func() string { return apiKey }
	}
	return c, nil
}

// BaseURL returns the endpoint the client posts to.
func (c *Client) BaseURL() string { return c.baseURL }

// HasAPIKey reports whether a personal key was given. The key itself is
// never exposed.
func (c *Client) HasAPIKey() bool { return c.key != nil }

// SourceContext returns what GetBookingLink sends by default ("" for none).
func (c *Client) SourceContext() string { return c.sourceContext }

// String describes the client without its key.
func (c *Client) String() string {
	if c == nil {
		return "obotravel.Client(nil)"
	}
	keyNote := "no key"
	if c.key != nil {
		keyNote = "with key"
	}
	return fmt.Sprintf("obotravel.Client(%s, %s)", c.baseURL, keyNote)
}

// GoString is what %#v prints; it leaves the key out.
func (c *Client) GoString() string {
	if c == nil {
		return "(*obotravel.Client)(nil)"
	}
	return fmt.Sprintf("&obotravel.Client{BaseURL:%q, HasAPIKey:%t, SourceContext:%q, Timeout:%s, MaxResponseBytes:%d}",
		c.baseURL, c.key != nil, c.sourceContext, c.timeout, c.maxResponseBytes)
}

// Format makes every fmt verb print String (or GoString for %#v), so fmt
// never reaches the unexported fields.
func (c *Client) Format(f fmt.State, verb rune) {
	if verb == 'v' && f.Flag('#') {
		_, _ = io.WriteString(f, c.GoString())
		return
	}
	_, _ = io.WriteString(f, c.String())
}

// ---------------------------------------------------------------------------
// Transport
// ---------------------------------------------------------------------------

type rpcAnswer struct {
	payload map[string]json.RawMessage // nil for a 202 or an empty body
	header  http.Header
}

func invalidResponse(status int, msg string) *TransportError {
	return &TransportError{Code: CodeInvalidResponse, Message: msg, Status: status}
}

func (c *Client) networkError(ctx context.Context, err error) *TransportError {
	// The underlying message is dropped on purpose: it can repeat request
	// details. Only the kind of failure is kept.
	var ne net.Error
	switch {
	case errors.Is(err, context.Canceled) || errors.Is(ctx.Err(), context.Canceled):
		return &TransportError{Code: CodeCanceled, Message: "the call was cancelled"}
	case errors.Is(err, context.DeadlineExceeded) || (errors.As(err, &ne) && ne.Timeout()):
		return &TransportError{Code: CodeTimeout, Message: "the request timed out", Retryable: true}
	}
	return &TransportError{Code: CodeNetworkError, Message: "could not reach the server", Retryable: true}
}

// post sends one JSON-RPC message in one HTTP request and reads the answer.
func (c *Client) post(ctx context.Context, message map[string]any) (*rpcAnswer, error) {
	if ctx == nil {
		ctx = context.Background()
	}
	body, err := json.Marshal(message)
	if err != nil {
		return nil, &TransportError{Code: CodeInvalidArguments, Message: "the request could not be encoded as JSON; nothing was sent"}
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, c.baseURL, bytes.NewReader(body))
	if err != nil {
		return nil, &TransportError{Code: CodeInvalidArguments, Message: "the request could not be built; nothing was sent"}
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Accept", "application/json")
	if c.userAgent != "" {
		req.Header.Set("User-Agent", c.userAgent)
	}
	if c.key != nil {
		req.Header.Set("X-OBO-Key", c.key())
	}
	resp, err := c.httpClient.Do(req)
	if err != nil {
		return nil, c.networkError(ctx, err)
	}
	defer resp.Body.Close()

	if resp.StatusCode >= 300 && resp.StatusCode < 400 {
		return nil, &TransportError{
			Code:    CodeRedirect,
			Message: fmt.Sprintf("the server answered with a redirect (HTTP %d); redirects are not followed", resp.StatusCode),
			Status:  resp.StatusCode,
		}
	}
	if resp.StatusCode == http.StatusUnauthorized {
		return nil, httpError(resp.StatusCode, nil, "")
	}
	tooLarge := &TransportError{
		Code:    CodeResponseTooLarge,
		Message: fmt.Sprintf("the server answer is larger than %d bytes", c.maxResponseBytes),
		Status:  resp.StatusCode,
	}
	if resp.ContentLength > c.maxResponseBytes {
		return nil, tooLarge
	}
	data, err := io.ReadAll(io.LimitReader(resp.Body, c.maxResponseBytes+1))
	if err != nil {
		return nil, c.networkError(ctx, err)
	}
	if int64(len(data)) > c.maxResponseBytes {
		return nil, tooLarge
	}
	retryAfter := resp.Header.Get("Retry-After")
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return nil, httpError(resp.StatusCode, data, retryAfter)
	}
	if resp.StatusCode == http.StatusAccepted || len(bytes.TrimSpace(data)) == 0 {
		return &rpcAnswer{header: resp.Header}, nil
	}
	var payload map[string]json.RawMessage
	if err := json.Unmarshal(data, &payload); err != nil || payload == nil {
		return nil, invalidResponse(resp.StatusCode, "the server answered with invalid JSON")
	}
	return &rpcAnswer{payload: payload, header: resp.Header}, nil
}

func isJSONObject(raw json.RawMessage) bool {
	trimmed := bytes.TrimSpace(raw)
	return len(trimmed) > 0 && trimmed[0] == '{'
}

// rpc sends a request and returns its result object.
func (c *Client) rpc(ctx context.Context, method string, params any) (json.RawMessage, http.Header, error) {
	message := map[string]any{"jsonrpc": "2.0", "id": c.nextID.Add(1), "method": method}
	if params != nil {
		message["params"] = params
	}
	answer, err := c.post(ctx, message)
	if err != nil {
		return nil, nil, err
	}
	if answer.payload == nil {
		return nil, nil, invalidResponse(0, "the server sent no answer to a request")
	}
	if rawErr, ok := answer.payload["error"]; ok && isJSONObject(rawErr) {
		var e map[string]any
		_ = json.Unmarshal(rawErr, &e)
		return nil, nil, rpcError(e, 0, answer.header.Get("Retry-After"))
	}
	result := answer.payload["result"]
	if !isJSONObject(result) {
		return nil, nil, invalidResponse(0, "the server answer has no result object")
	}
	return result, answer.header, nil
}

// ---------------------------------------------------------------------------
// Protocol methods
// ---------------------------------------------------------------------------

// Initialize runs the optional MCP handshake. The server is stateless, so
// tools work without it. An empty protocolVersion asks for the newest.
func (c *Client) Initialize(ctx context.Context, protocolVersion string) (*InitializeResult, error) {
	if protocolVersion == "" {
		protocolVersion = ProtocolVersions[0]
	}
	params := map[string]any{
		"protocolVersion": protocolVersion,
		"capabilities":    map[string]any{},
		"clientInfo":      map[string]any{"name": "obo-travel-go", "version": Version},
	}
	raw, _, err := c.rpc(ctx, "initialize", params)
	if err != nil {
		return nil, err
	}
	out := &InitializeResult{}
	decodeLoose(raw, out)
	out.Raw = raw
	return out, nil
}

// Notify sends a JSON-RPC notification (a message without an id), such as
// "notifications/initialized". The server answers 202 with no body.
func (c *Client) Notify(ctx context.Context, method string) error {
	_, err := c.post(ctx, map[string]any{"jsonrpc": "2.0", "method": method})
	return err
}

// Ping checks that the server answers. It does not count against the limits.
func (c *Client) Ping(ctx context.Context) error {
	_, _, err := c.rpc(ctx, "ping", nil)
	return err
}

// ListTools returns the server's own tool list, with each input schema.
func (c *Client) ListTools(ctx context.Context) ([]ServerTool, error) {
	raw, _, err := c.rpc(ctx, "tools/list", nil)
	if err != nil {
		return nil, err
	}
	var list struct {
		Tools []json.RawMessage `json:"tools"`
	}
	decodeLoose(raw, &list)
	tools := make([]ServerTool, 0, len(list.Tools))
	for _, t := range list.Tools {
		var tool ServerTool
		decodeLoose(t, &tool)
		if tool.Name == "" {
			continue
		}
		tool.Raw = t
		tools = append(tools, tool)
	}
	return tools, nil
}

// CallTool calls any tool by name. args may be nil, a map or any value that
// encodes as a JSON object (such as one of the Args structs of this package).
// It returns a *ToolError when the tool answers with isError true.
func (c *Client) CallTool(ctx context.Context, name string, args any) (*ToolResult, error) {
	arguments := json.RawMessage("{}")
	if args != nil {
		encoded, err := json.Marshal(args)
		if err != nil {
			return nil, &TransportError{Code: CodeInvalidArguments, Message: "the arguments could not be encoded as JSON; nothing was sent"}
		}
		if string(encoded) != "null" {
			if !isJSONObject(encoded) {
				return nil, &TransportError{Code: CodeInvalidArguments, Message: "the arguments must encode as a JSON object; nothing was sent"}
			}
			arguments = encoded
		}
	}
	raw, header, err := c.rpc(ctx, "tools/call", map[string]any{"name": name, "arguments": arguments})
	if err != nil {
		return nil, err
	}
	var result struct {
		Content []struct {
			Type string `json:"type"`
			Text string `json:"text"`
		} `json:"content"`
		StructuredContent json.RawMessage `json:"structuredContent"`
		IsError           bool            `json:"isError"`
		Meta              struct {
			CorrelationID string `json:"correlation_id"`
		} `json:"_meta"`
	}
	decodeLoose(raw, &result)
	var texts []string
	for _, part := range result.Content {
		if part.Type == "text" {
			texts = append(texts, part.Text)
		}
	}
	text := strings.Join(texts, "\n")
	structured := json.RawMessage("{}")
	switch {
	case isJSONObject(result.StructuredContent):
		structured = result.StructuredContent
	case isJSONObject(json.RawMessage(text)) && json.Valid([]byte(text)):
		structured = json.RawMessage(text)
	}
	if result.IsError {
		var body struct {
			Error any `json:"error"`
		}
		_ = json.Unmarshal(structured, &body)
		return nil, toolErrorFrom(body.Error, result.Meta.CorrelationID, header.Get("Retry-After"))
	}
	return &ToolResult{
		Name:          name,
		Structured:    structured,
		Text:          text,
		CorrelationID: result.Meta.CorrelationID,
		Raw:           raw,
	}, nil
}

// decodeLoose fills out from raw as far as the types allow. A field whose
// JSON type does not match is left at its zero value instead of failing the
// whole result, so a server that changes one field does not break the rest.
func decodeLoose(raw json.RawMessage, out any) {
	_ = json.Unmarshal(raw, out)
}

// call runs a tool and decodes its structured result into out.
func (c *Client) call(ctx context.Context, name string, args any, out rawSetter) error {
	res, err := c.CallTool(ctx, name, args)
	if err != nil {
		return err
	}
	decodeLoose(res.Structured, out)
	out.setRaw(res.Structured)
	return nil
}
