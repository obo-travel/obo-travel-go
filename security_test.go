package obotravel_test

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"strings"
	"testing"

	obotravel "github.com/obo-travel/obo-travel-go"
	"github.com/obo-travel/obo-travel-go/internal/mockmcp"
)

const testKey = "fake-key-for-tests-only"

func assertNoKey(t *testing.T, where, text string) {
	t.Helper()
	if strings.Contains(text, testKey) {
		t.Errorf("%s shows the key: %s", where, text)
	}
}

func TestKeySentInHeader(t *testing.T) {
	m := startMock(t)
	c := newClient(t, m, obotravel.WithAPIKey(testKey))
	if err := catalogueCall(c); err != nil {
		t.Fatal(err)
	}
	if got := onlyRequest(t, m).Header.Get("X-OBO-Key"); got != testKey {
		t.Errorf("X-OBO-Key header %q", got)
	}
	if !c.HasAPIKey() {
		t.Error("HasAPIKey")
	}
}

func TestKeyRefusedOverRemoteHTTP(t *testing.T) {
	for _, u := range []string{"http://example.com/mcp", "http://10.0.0.1/mcp", "http://localhost.example.com/mcp"} {
		c, err := obotravel.New(obotravel.WithBaseURL(u), obotravel.WithAPIKey(testKey))
		if err == nil || c != nil {
			t.Errorf("%s: key accepted over plain http", u)
			continue
		}
		assertNoKey(t, "New error", err.Error())
	}
	for _, u := range []string{"http://localhost:8080/mcp", "http://127.0.0.1/mcp", "http://[::1]:9000/mcp", "https://example.com/mcp"} {
		if _, err := obotravel.New(obotravel.WithBaseURL(u), obotravel.WithAPIKey(testKey)); err != nil {
			t.Errorf("%s: %v", u, err)
		}
	}
	// Without a key, plain http is allowed anywhere.
	if _, err := obotravel.New(obotravel.WithBaseURL("http://example.com/mcp")); err != nil {
		t.Errorf("no key over http: %v", err)
	}
}

func TestKeyAbsentFromEveryFmtVerb(t *testing.T) {
	m := startMock(t)
	c := newClient(t, m, obotravel.WithAPIKey(testKey))
	verbs := []string{"%v", "%+v", "%#v", "%s", "%q", "%x", "%X", "%T", "%d", "%p"}
	for _, verb := range verbs {
		assertNoKey(t, "pointer "+verb, fmt.Sprintf(verb, c))
		// A copied value prints its unexported fields; the key is held in a
		// closure, which fmt prints as an address.
		assertNoKey(t, "value "+verb, fmt.Sprintf(verb, *c))
		assertNoKey(t, "in a struct "+verb, fmt.Sprintf(verb, struct{ C *obotravel.Client }{c}))
	}
	assertNoKey(t, "Sprint", fmt.Sprint(c, *c))
	assertNoKey(t, "Sprintln", fmt.Sprintln(c))
	if !strings.Contains(c.String(), "with key") {
		t.Errorf("String: %s", c.String())
	}
}

func TestKeyAbsentFromEveryError(t *testing.T) {
	modes := []mockmcp.Mode{
		mockmcp.RateLimited, mockmcp.ToolError, mockmcp.Unavailable, mockmcp.Unauthorized,
		mockmcp.Malformed, mockmcp.ParseError, mockmcp.Redirect, mockmcp.Oversized, mockmcp.Accepted,
	}
	m := startMock(t)
	c := newClient(t, m, obotravel.WithAPIKey(testKey))
	for _, mode := range modes {
		m.Reset()
		m.SetMode(mode)
		for _, err := range []error{catalogueCall(c), c.Ping(context.Background())} {
			if err == nil {
				continue
			}
			assertNoKey(t, string(mode)+" Error()", err.Error())
			assertNoKey(t, string(mode)+" %+v", fmt.Sprintf("%+v %#v", err, err))
		}
	}
}

func TestTransportErrorTextDropsTheKey(t *testing.T) {
	leaky := roundTripFunc(func(r *http.Request) (*http.Response, error) {
		return nil, errors.New("dial failed while sending X-OBO-Key " + r.Header.Get("X-OBO-Key"))
	})
	c, err := obotravel.New(obotravel.WithBaseURL("https://example.invalid/mcp"),
		obotravel.WithAPIKey(testKey), obotravel.WithHTTPClient(&http.Client{Transport: leaky}))
	if err != nil {
		t.Fatal(err)
	}
	err = catalogueCall(c)
	te := asTransport(t, err)
	if te.Code != obotravel.CodeNetworkError || !te.Retryable {
		t.Errorf("got %+v", te)
	}
	assertNoKey(t, "Error()", err.Error())
	assertNoKey(t, "%+v", fmt.Sprintf("%+v %#v", err, err))
	for e := errors.Unwrap(err); e != nil; e = errors.Unwrap(e) {
		assertNoKey(t, "wrapped error", e.Error())
	}
	_, err = c.ListTools(context.Background())
	assertNoKey(t, "ListTools", fmt.Sprintf("%v", err))
}
