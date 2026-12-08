package obotravel_test

import (
	"context"
	"errors"
	"net/http"
	"testing"
	"time"

	obotravel "github.com/obo-travel/obo-travel-go"
	"github.com/obo-travel/obo-travel-go/internal/mockmcp"
)

func catalogueCall(c *obotravel.Client) error {
	_, err := c.GetHotelDetails(context.Background(), obotravel.GetHotelDetailsArgs{HotelID: "h_example_001"})
	return err
}

func asTransport(t *testing.T, err error) *obotravel.TransportError {
	t.Helper()
	var te *obotravel.TransportError
	if !errors.As(err, &te) {
		t.Fatalf("want *TransportError, got %T: %v", err, err)
	}
	return te
}

func TestEveryToolErrorCodeMaps(t *testing.T) {
	codes := map[string]bool{
		obotravel.CodeInvalidInput:         false,
		obotravel.CodeInvalidDates:         false,
		obotravel.CodeInvalidOccupancy:     false,
		obotravel.CodeDestinationNotFound:  false,
		obotravel.CodeDestinationAmbiguous: false,
		obotravel.CodeHotelNotFound:        false,
		obotravel.CodeUnsupportedCurrency:  false,
		obotravel.CodeNoAvailability:       true,
		obotravel.CodeUpstreamTimeout:      true,
		obotravel.CodeUpstreamError:        true,
		obotravel.CodeRateLimited:          true,
		obotravel.CodeOfferExpired:         true,
		obotravel.CodePriceChanged:         true,
		obotravel.CodeToolBudgetExceeded:   true,
		obotravel.CodeInternal:             true,
		"A_CODE_FROM_A_NEWER_SERVER":       false,
	}
	m := startMock(t)
	c := newClient(t, m)
	m.SetMode(mockmcp.ToolError)
	for code, retryable := range codes {
		m.Reset()
		m.SetMode(mockmcp.ToolError)
		m.SetError(code, map[string]any{"field": "check_in"})
		err := catalogueCall(c)
		var te *obotravel.ToolError
		if !errors.As(err, &te) {
			t.Fatalf("%s: want *ToolError, got %T", code, err)
		}
		if te.Code != code || te.Retryable != retryable || te.CorrelationID != "corr_mock_error" ||
			te.SuggestedAction != "Mock suggested action." || te.Details["field"] != "check_in" || te.Message == "" {
			t.Errorf("%s: %+v", code, te)
		}
		if obotravel.IsRetryableCode(code) != retryable {
			t.Errorf("IsRetryableCode(%s)", code)
		}
		onlyRequest(t, m)
	}
}

func TestToolErrorWithoutFlagOrCode(t *testing.T) {
	body := `{"jsonrpc":"2.0","id":1,"result":{"content":[],"structuredContent":{"error":{"code":"UPSTREAM_TIMEOUT","message":"slow"}},"isError":true}}`
	srv, _ := canned(t, 200, nil, body)
	c, _ := obotravel.New(obotravel.WithBaseURL(srv.URL))
	var te *obotravel.ToolError
	if err := catalogueCall(c); !errors.As(err, &te) || !te.Retryable || te.Details == nil {
		t.Errorf("fallback retryable: %+v", te)
	}

	srv2, _ := canned(t, 200, nil, `{"jsonrpc":"2.0","id":1,"result":{"isError":true}}`)
	c2, _ := obotravel.New(obotravel.WithBaseURL(srv2.URL))
	if err := catalogueCall(c2); !errors.As(err, &te) || te.Code != obotravel.CodeUnknownError || te.Retryable {
		t.Errorf("missing code: %+v", te)
	}
}

func TestRateLimitedTool(t *testing.T) {
	m := startMock(t)
	c := newClient(t, m)
	m.SetMode(mockmcp.RateLimited)
	var te *obotravel.ToolError
	if err := catalogueCall(c); !errors.As(err, &te) {
		t.Fatalf("got %T", err)
	}
	if te.Code != obotravel.CodeRateLimited || !te.Retryable || te.RetryAfter != 30*time.Second {
		t.Errorf("%+v", te)
	}
	onlyRequest(t, m)
}

func TestRateLimitedRPC(t *testing.T) {
	m := startMock(t)
	c := newClient(t, m)
	m.SetMode(mockmcp.RateLimited)
	_, err := c.ListTools(context.Background())
	te := asTransport(t, err)
	if te.Code != obotravel.CodeRateLimited || te.RPCCode != -32000 || !te.Retryable || te.RetryAfter != 42*time.Second {
		t.Errorf("%+v", te)
	}
	onlyRequest(t, m)

	m.Reset()
	m.SetMode(mockmcp.RateLimited)
	if err := c.Ping(context.Background()); err != nil {
		t.Errorf("ping is free: %v", err)
	}
}

func TestTransportErrorModes(t *testing.T) {
	cases := []struct {
		mode       mockmcp.Mode
		code       string
		status     int
		rpcCode    int
		retryable  bool
		retryAfter time.Duration
	}{
		{mockmcp.Unavailable, obotravel.CodeUnavailable, 503, 0, true, 90 * time.Second},
		{mockmcp.Unauthorized, obotravel.CodeInvalidAPIKey, 401, 0, false, 0},
		{mockmcp.Malformed, obotravel.CodeInvalidResponse, 200, 0, false, 0},
		{mockmcp.ParseError, obotravel.CodeRPCError, 400, -32700, false, 0},
		{mockmcp.Redirect, obotravel.CodeRedirect, 302, 0, false, 0},
		{mockmcp.Oversized, obotravel.CodeResponseTooLarge, 200, 0, false, 0},
		{mockmcp.Accepted, obotravel.CodeInvalidResponse, 0, 0, false, 0},
	}
	for _, tc := range cases {
		t.Run(string(tc.mode), func(t *testing.T) {
			m := startMock(t)
			c := newClient(t, m)
			m.SetMode(tc.mode)
			te := asTransport(t, catalogueCall(c))
			if te.Code != tc.code || te.Status != tc.status || te.RPCCode != tc.rpcCode || te.Retryable != tc.retryable || te.RetryAfter != tc.retryAfter {
				t.Errorf("got %+v", te)
			}
			if req := onlyRequest(t, m); req.Path != "/mcp" {
				t.Errorf("request went to %s", req.Path)
			}
		})
	}
}

func TestRedirectNotFollowedWithKey(t *testing.T) {
	m := startMock(t)
	const key = "obo_test_key_redirect_9f3a"
	c := newClient(t, m, obotravel.WithAPIKey(key))
	m.SetMode(mockmcp.Redirect)
	err := catalogueCall(c)
	if te := asTransport(t, err); te.Code != obotravel.CodeRedirect {
		t.Fatalf("got %+v", te)
	}
	for _, r := range m.Requests() {
		if r.Path != "/mcp" {
			t.Errorf("the redirect target was requested: %s", r.Path)
		}
	}
	onlyRequest(t, m)

	// A caller's http.Client that would follow redirects is copied with
	// redirects switched off, and the caller's client is left unchanged.
	follow := &http.Client{}
	c2 := newClient(t, m, obotravel.WithHTTPClient(follow), obotravel.WithAPIKey(key))
	m.Reset()
	m.SetMode(mockmcp.Redirect)
	if te := asTransport(t, catalogueCall(c2)); te.Code != obotravel.CodeRedirect {
		t.Errorf("got %+v", te)
	}
	onlyRequest(t, m)
	if follow.CheckRedirect != nil {
		t.Error("the caller's http.Client was changed")
	}
}

func TestSizeCap(t *testing.T) {
	m := startMock(t)
	c := newClient(t, m, obotravel.WithMaxResponseBytes(1000))
	if te := asTransport(t, catalogueCall(c)); te.Code != obotravel.CodeResponseTooLarge {
		t.Errorf("got %+v", te)
	}

	// A declared Content-Length over the cap fails before the body is read.
	srv, _ := canned(t, 200, map[string]string{"Content-Length": "2000"}, string(make([]byte, 2000)))
	c2, _ := obotravel.New(obotravel.WithBaseURL(srv.URL), obotravel.WithMaxResponseBytes(1000))
	if te := asTransport(t, catalogueCall(c2)); te.Code != obotravel.CodeResponseTooLarge {
		t.Errorf("got %+v", te)
	}

	// Exactly at the cap is fine.
	body := toolAnswer(`{"hotel":{"name":"X"}}`)
	srv3, _ := canned(t, 200, nil, body)
	c3, _ := obotravel.New(obotravel.WithBaseURL(srv3.URL), obotravel.WithMaxResponseBytes(int64(len(body))))
	if err := catalogueCall(c3); err != nil {
		t.Errorf("at the cap: %v", err)
	}
}

func TestPlainJSON503AndOtherStatuses(t *testing.T) {
	srv, _ := canned(t, 503, map[string]string{"Retry-After": "120"}, "Service unavailable")
	c, _ := obotravel.New(obotravel.WithBaseURL(srv.URL))
	if te := asTransport(t, catalogueCall(c)); te.Code != obotravel.CodeUnavailable || te.RetryAfter != 120*time.Second || !te.Retryable {
		t.Errorf("text 503: %+v", te)
	}

	srv2, _ := canned(t, 500, nil, `{"oops":true}`)
	c2, _ := obotravel.New(obotravel.WithBaseURL(srv2.URL))
	if te := asTransport(t, catalogueCall(c2)); te.Code != obotravel.CodeHTTPError || te.Status != 500 || !te.Retryable {
		t.Errorf("500: %+v", te)
	}

	srv3, _ := canned(t, 400, nil, `{"jsonrpc":"2.0","id":null,"error":{"code":-32600,"message":"Invalid Request"}}`)
	c3, _ := obotravel.New(obotravel.WithBaseURL(srv3.URL))
	if te := asTransport(t, catalogueCall(c3)); te.RPCCode != -32600 || te.Status != 400 || te.Retryable {
		t.Errorf("-32600: %+v", te)
	}

	srv4, _ := canned(t, 200, nil, `{"jsonrpc":"2.0","id":1,"result":[1,2]}`)
	c4, _ := obotravel.New(obotravel.WithBaseURL(srv4.URL))
	if te := asTransport(t, catalogueCall(c4)); te.Code != obotravel.CodeInvalidResponse {
		t.Errorf("non object result: %+v", te)
	}
}

func TestTimeoutAndCancel(t *testing.T) {
	block := roundTripFunc(func(r *http.Request) (*http.Response, error) {
		<-r.Context().Done()
		return nil, r.Context().Err()
	})
	c, _ := obotravel.New(obotravel.WithBaseURL("https://example.invalid/mcp"),
		obotravel.WithHTTPClient(&http.Client{Transport: block}), obotravel.WithTimeout(20*time.Millisecond))
	err := catalogueCall(c)
	if te := asTransport(t, err); te.Code != obotravel.CodeTimeout || !te.Retryable || !errors.Is(err, context.DeadlineExceeded) {
		t.Errorf("timeout: %+v", te)
	}

	c2, _ := obotravel.New(obotravel.WithBaseURL("https://example.invalid/mcp"), obotravel.WithHTTPClient(&http.Client{Transport: block}))
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	_, err = c2.GetTripIdeas(ctx, obotravel.GetTripIdeasArgs{})
	if te := asTransport(t, err); te.Code != obotravel.CodeCanceled || !errors.Is(err, context.Canceled) {
		t.Errorf("cancel: %+v", te)
	}
}

type roundTripFunc func(*http.Request) (*http.Response, error)

func (f roundTripFunc) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }
