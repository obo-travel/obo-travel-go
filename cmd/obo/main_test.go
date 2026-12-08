package main

import (
	"bytes"
	"context"
	"encoding/json"
	"strings"
	"testing"

	"github.com/obo-travel/obo-travel-go/internal/mockmcp"
)

const cliKey = "obo_cli_key_7a2e9d41"

func runCLI(t *testing.T, env map[string]string, args ...string) (int, string, string) {
	t.Helper()
	var stdout, stderr bytes.Buffer
	code := run(context.Background(), args, func(k string) string { return env[k] }, &stdout, &stderr)
	return code, stdout.String(), stderr.String()
}

func startMock(t *testing.T) *mockmcp.Server {
	t.Helper()
	m := mockmcp.Start()
	t.Cleanup(m.Close)
	return m
}

func TestCatalogueCommands(t *testing.T) {
	m := startMock(t)
	env := map[string]string{"OBO_KEY": cliKey}
	cases := []struct {
		args []string
		want string
	}{
		{[]string{"destinations", "Lisbon"}, "d_example_lisbon  Lisbon (city, PT)"},
		{[]string{"weekends", "Lisbon", "-weeks", "8"}, "2027-05-14 to 2027-05-16  180 USD"},
		{[]string{"ideas", "-theme", "city_break"}, "Lisbon: Walkable old town"},
		{[]string{"brand", "Example Collection"}, "Example Collection  from 80 USD"},
		{[]string{"details", "h_example_001"}, "Harbour View Hotel (4 stars)"},
		{[]string{"link", "-hotel-id", "h_example_001"}, "expires at 2027-05-01T10:30:00Z"},
		{[]string{"tools"}, "search_hotels"},
		{[]string{"search", "Lisbon", "-check-in", "2027-05-12", "-check-out", "2027-05-15"}, "h_example_001  Harbour View Hotel (4 stars)  300 USD"},
		{[]string{"offers", "h_example_001", "-check-in", "2027-05-12", "-check-out", "2027-05-15"}, "0123456789abcdef01234567  Double Room  Room only  300 USD"},
		{[]string{"calendar", "h_example_001", "-start", "2027-05-01"}, "2027-05-04  no price"},
	}
	for _, tc := range cases {
		t.Run(tc.args[0], func(t *testing.T) {
			m.Reset()
			args := append([]string{"-base-url", m.MCPURL()}, tc.args...)
			code, out, errOut := runCLI(t, env, args...)
			if code != 0 {
				t.Fatalf("exit %d, stderr %s", code, errOut)
			}
			if !strings.Contains(out, tc.want) {
				t.Errorf("stdout lacks %q:\n%s", tc.want, out)
			}
			reqs := m.Requests()
			if len(reqs) != 1 {
				t.Errorf("%d requests", len(reqs))
			}
			if reqs[0].Header.Get("X-OBO-Key") != cliKey {
				t.Error("the key from OBO_KEY was not sent")
			}
			if strings.Contains(out+errOut, cliKey) {
				t.Error("the key was printed")
			}
		})
	}
}

func TestToolsMarksLive(t *testing.T) {
	m := startMock(t)
	_, out, _ := runCLI(t, nil, "-base-url", m.MCPURL(), "tools")
	for _, line := range strings.Split(strings.TrimSpace(out), "\n") {
		fields := strings.Fields(line)
		live := fields[0] == "search_hotels" || fields[0] == "get_price_calendar"
		if live && fields[1] != "live" || fields[0] == "get_trip_ideas" && fields[1] != "catalogue" {
			t.Errorf("line %q", line)
		}
	}
}

func TestJSONOutput(t *testing.T) {
	m := startMock(t)
	code, out, _ := runCLI(t, nil, "-base-url", m.MCPURL(), "-json", "weekends", "Lisbon")
	var v map[string]any
	if code != 0 || json.Unmarshal([]byte(out), &v) != nil || v["destination"] != "Lisbon" {
		t.Fatalf("exit %d, output %s", code, out)
	}
	// The flag also works after the command and its argument.
	code, out, _ = runCLI(t, nil, "-base-url", m.MCPURL(), "details", "h_example_001", "-json")
	if code != 0 || json.Unmarshal([]byte(out), &v) != nil || v["hotel"] == nil {
		t.Fatalf("exit %d, output %s", code, out)
	}
}

func TestErrorsExitOne(t *testing.T) {
	m := startMock(t)
	env := map[string]string{"OBO_KEY": cliKey}
	m.SetMode(mockmcp.RateLimited)
	code, out, errOut := runCLI(t, env, "-base-url", m.MCPURL(), "details", "h_example_001")
	if code != 1 || out != "" || !strings.Contains(errOut, "RATE_LIMITED") || !strings.Contains(errOut, "30 seconds") {
		t.Errorf("exit %d, stderr %q", code, errOut)
	}

	for _, mode := range []mockmcp.Mode{mockmcp.Unavailable, mockmcp.Unauthorized, mockmcp.Redirect, mockmcp.Malformed} {
		m.Reset()
		m.SetMode(mode)
		code, out, errOut = runCLI(t, env, "-base-url", m.MCPURL(), "-key", cliKey, "ideas")
		if code != 1 || !strings.HasPrefix(errOut, "error: ") {
			t.Errorf("%s: exit %d, stderr %q", mode, code, errOut)
		}
		if strings.Contains(out+errOut, cliKey) {
			t.Errorf("%s: the key was printed", mode)
		}
	}

	m.Reset()
	m.SetMode(mockmcp.ToolError)
	m.SetError("HOTEL_NOT_FOUND", nil)
	_, _, errOut = runCLI(t, nil, "-base-url", m.MCPURL(), "details", "nope")
	if !strings.Contains(errOut, "HOTEL_NOT_FOUND") || !strings.Contains(errOut, "not retryable") || !strings.Contains(errOut, "hint: Mock suggested action.") {
		t.Errorf("stderr %q", errOut)
	}
}

func TestUsageExitsTwo(t *testing.T) {
	m := startMock(t)
	for _, args := range [][]string{
		{},
		{"nope"},
		{"destinations"},
		{"search", "Lisbon"},
		{"-not-a-flag"},
		{"-base-url", "http://example.com/mcp", "-key", cliKey, "ideas"},
	} {
		code, out, errOut := runCLI(t, nil, args...)
		if code != 2 {
			t.Errorf("%v: exit %d", args, code)
		}
		if strings.Contains(out+errOut, cliKey) {
			t.Errorf("%v: the key was printed", args)
		}
	}
	if n := len(m.Requests()); n != 0 {
		t.Errorf("usage errors sent %d requests", n)
	}
}

func TestLiveHelpText(t *testing.T) {
	for _, cmd := range []string{"search", "offers", "calendar"} {
		code, _, errOut := runCLI(t, nil, cmd, "-h")
		if code != 0 || !strings.Contains(errOut, "live price search, counts against the live limits") {
			t.Errorf("%s help: exit %d, %q", cmd, code, errOut)
		}
	}
	_, _, errOut := runCLI(t, nil, "-h")
	if strings.Count(errOut, "live price search, counts against the live limits") != 3 {
		t.Errorf("top help:\n%s", errOut)
	}
}

func TestVersion(t *testing.T) {
	code, out, _ := runCLI(t, nil, "-version")
	if code != 0 || !strings.HasPrefix(out, "obo-travel-go ") {
		t.Errorf("exit %d, %q", code, out)
	}
}

func TestLinkRoomFlags(t *testing.T) {
	m := startMock(t)
	code, _, errOut := runCLI(t, nil, "-base-url", m.MCPURL(), "link", "-hotel-id", "h_example_001",
		"-rooms", "2", "-children", "1", "-children-ages", "7, 9")
	if code != 0 {
		t.Fatalf("exit %d, stderr %s", code, errOut)
	}
	params, _ := m.Requests()[0].Body["params"].(map[string]any)
	args, _ := params["arguments"].(map[string]any)
	got, _ := json.Marshal(map[string]any{"rooms": args["rooms"], "children": args["children"], "children_ages": args["children_ages"]})
	if string(got) != `{"children":1,"children_ages":[7,9],"rooms":2}` {
		t.Errorf("arguments %s", got)
	}
	if code, _, _ := runCLI(t, nil, "-base-url", m.MCPURL(), "link", "-children-ages", "seven"); code != 2 {
		t.Errorf("a bad age gave exit %d, want 2", code)
	}
}
