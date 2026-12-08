# obo-travel-go

A Go client for the OBO Travel public MCP server, a read only hotel search service run by One Booking Online. It gives you one method for each of the 14 public search tools, typed arguments and results, and a single binary command line, using only the standard library.

```bash
go get github.com/obo-travel/obo-travel-go@latest
```

> **Warning:** this module is fetched from GitHub through the module path shown above. Install it only from that path. A module of another path, or a package of this name on any registry, is not ours.

```bash
go install github.com/obo-travel/obo-travel-go/cmd/obo@latest
```

> **Warning:** the same applies to the command line: install it only from the path shown above. A module of another path is not ours.

```go
package main

import (
	"context"
	"fmt"

	obotravel "github.com/obo-travel/obo-travel-go"
)

func main() {
	ctx := context.Background()
	client, err := obotravel.New()
	if err != nil {
		panic(err)
	}

	places, err := client.SearchDestinations(ctx, obotravel.SearchDestinationsArgs{Query: "Lisbon"})
	if err != nil {
		panic(err)
	}
	if len(places.Candidates) == 0 {
		return
	}
	place := places.Candidates[0]
	fmt.Println(place.Name, place.DestinationID)

	found, err := client.FindCheapestWeekends(ctx, obotravel.FindCheapestWeekendsArgs{DestinationID: place.DestinationID, Weeks: 8})
	if err != nil {
		panic(err)
	}
	for _, w := range found.Weekends {
		// Indicative totals from tracked prices: confirm with SearchHotels.
		fmt.Println(w.CheckIn, "to", w.CheckOut, w.Price.Text())
	}
}
```

Against the mock server in `internal/mockmcp` it prints (real answers differ; the same code is the package example in `example_test.go`):

```text
Lisbon d_example_lisbon
2027-05-14 to 2027-05-16 180 USD
2027-05-21 to 2027-05-23 200 USD
```

Both calls above are catalogue tools: they answer from data the site already holds instead of running a live price search (a landmark lookup in `SearchDestinations` can still count as one live call). [The tool reference](https://onebookingonline.com/mcp) gives an overview; `client.ListTools(ctx)` returns every tool with its full input schema. Go 1.24 or newer.

## The client

```go
client, err := obotravel.New(
	obotravel.WithAPIKey(os.Getenv("OBO_KEY")),     // optional personal key, sent as X-OBO-Key
	obotravel.WithTimeout(30*time.Second),          // the default
	obotravel.WithSourceContext("github-go"),       // sent by GetBookingLink; "" sends none
	// WithBaseURL, WithHTTPClient, WithUserAgent and WithMaxResponseBytes (default 8 MB) too
)
```

`WithHTTPClient` copies your client and switches its redirects off, but its `Transport` and cookie `Jar` are used as they are: a `RoundTripper` that follows redirects itself, logs headers or uses a proxy still does so, and the key header goes through it.

- One method per tool, each taking a `context.Context` and an args struct: `SearchDestinations`, `SearchHotels`, `GetHotelDetails`, `GetHotelOffers`, `GetOfferPolicies`, `GetPriceCalendar`, `FindDeals`, `PlanTrips`, `GetTripIdeas`, `ListBrandHotels`, `CompareHotels`, `SearchFlexibleDates`, `FindCheapestWeekends`, `GetBookingLink`.
- Zero values are left out of the request. Where an explicit `false` or `0` means something (`RefundableOnly`, `MinStars`, `Offset`, `Children`, coordinates), the field is a pointer: use `obotravel.Bool(false)`, `obotravel.Int(0)` or `obotravel.Float(0)` to send it.
- Occupancy is an embedded `Occupancy` struct: `Adults` (1 to 8 per room), `Children` (0 to 4 per room), `ChildrenAges`, and `Rooms` as `obotravel.RoomCount(2)` or `obotravel.RoomList(obotravel.RoomSpec{Adults: 2, Children: []int{7}})`.
- Results are typed (`HotelSearch`, `HotelOffers`, `Weekends`, `BookingLink` and so on). Unknown fields are ignored, missing ones stay at their zero value, a field whose JSON type changes is left at its zero value instead of failing the call, and the structured answer is kept in `Raw` (a `json.RawMessage`). New server fields never break your code.
- `client.CallTool(ctx, name, args)` is the generic path. It returns a `*ToolResult` with `Structured`, `Text`, `CorrelationID` and `Raw`; `Decode(&v)` fills your own type.
- `ListTools`, `Ping`, `Initialize` and `Notify` are there too. You do not need to call `Initialize` first: the server is stateless.
- Results carry links to the website (`BookingURL`, `HotelURL`, `SearchURL`, `PlannerURL`). Show them or pass them on exactly as received.
- `SearchHotels` returns one page per call. For the next page, call it again yourself with `Offset: res.NextOffset`.
- Each method sends exactly one HTTP request. A `Client` is safe for concurrent use.

## The command line

```text
obo destinations Lisbon
obo weekends Lisbon -weeks 8
obo ideas -theme beach
obo brand "Example Collection"
obo details HOTEL_ID
obo link -hotel-id HOTEL_ID -check-in 2027-05-12 -check-out 2027-05-15 -rooms 2 -children 1 -children-ages 7
obo tools
obo search Lisbon -check-in 2027-05-12 -check-out 2027-05-15 -adults 2
obo offers HOTEL_ID -check-in 2027-05-12 -check-out 2027-05-15
obo calendar HOTEL_ID -start 2027-05-01 -end 2027-05-31
```

`search`, `offers` and `calendar` each run a live price search and count against the live limits; the others are catalogue calls. The output is short readable text; `-json` prints the structured result instead. `-base-url` points it at another endpoint. Flags may come before or after the arguments.

The personal key comes only from the `OBO_KEY` environment variable or the `-key` flag (the variable is better: a flag shows in the process list). It is sent in a header and never printed. Exit codes: 0 ok, 1 tool or transport error (one line on stderr with the code and whether a later call may succeed), 2 usage.

## Errors and limits

A failed call returns a `*ToolError` or a `*TransportError`. Use `errors.As`:

```go
_, err := client.SearchHotels(ctx, args)
var toolErr *obotravel.ToolError
var transportErr *obotravel.TransportError
switch {
case errors.As(err, &toolErr):
	fmt.Println(toolErr.Code, toolErr.Message, toolErr.SuggestedAction, toolErr.RetryAfter)
case errors.As(err, &transportErr):
	fmt.Println(transportErr.Code, transportErr.Status, transportErr.RetryAfter)
}
```

- `*ToolError`: the tool answered with an error. Fields `Code`, `Message`, `Retryable`, `SuggestedAction`, `Details`, `CorrelationID`, `RetryAfter`. `Retryable` is the flag the server sent; without one it comes from the code. A code this package does not know still arrives as a `*ToolError`.
- `*TransportError`: HTTP, network, JSON or JSON-RPC failures. Fields `Code`, `Message`, `Status`, `RPCCode`, `Retryable`, `RetryAfter`. A timeout matches `errors.Is(err, context.DeadlineExceeded)`, a cancelled context `context.Canceled`.

| Situation | Type and `Code` | Retryable |
| --- | --- | --- |
| `INVALID_INPUT`, `INVALID_DATES`, `INVALID_OCCUPANCY`, `DESTINATION_NOT_FOUND`, `DESTINATION_AMBIGUOUS`, `HOTEL_NOT_FOUND`, `UNSUPPORTED_CURRENCY` | `*ToolError` | no |
| `NO_AVAILABILITY`, `UPSTREAM_TIMEOUT`, `UPSTREAM_ERROR`, `RATE_LIMITED`, `OFFER_EXPIRED`, `PRICE_CHANGED`, `TOOL_BUDGET_EXCEEDED`, `INTERNAL`, `OFFER_NOT_AVAILABLE` | `*ToolError` | yes |
| A code this package does not know yet | `*ToolError` | as the server says |
| HTTP 401: the server did not accept the personal key | `*TransportError`, `INVALID_API_KEY` | no |
| A limit hit on `tools/list` or `initialize` (JSON-RPC -32000) | `*TransportError`, `RATE_LIMITED` | yes |
| HTTP 503 | `*TransportError`, `UNAVAILABLE` | yes |
| Network failure, timeout | `*TransportError`, `NETWORK_ERROR`, `TIMEOUT` | yes |
| A cancelled context | `*TransportError`, `CANCELED` | no |
| Bad JSON, a redirect, an answer over the size cap | `*TransportError`, `INVALID_RESPONSE`, `REDIRECT`, `RESPONSE_TOO_LARGE` | no |
| Arguments that are not a JSON object; nothing is sent | `*TransportError`, `INVALID_ARGUMENTS` | no |

The limits count per IP address: all requests together and, separately, the live price tools, each per minute and per day; some live tools count as more than one call. The tool reference linked above has the figures. A personal key, created by a signed-in user on the website's developer page, makes the limits count per key instead.

The client never calls again by itself and never waits. When an error is retryable, deciding whether and when to call again is up to you; `RetryAfter` carries the server's hint when it sent one.

## The personal key

The key is optional. It is taken only from `WithAPIKey`, kept in an unexported field of the client and sent as the `X-OBO-Key` header. `String`, `GoString` and `Format` leave it out, so no `fmt` verb prints it, and no error text contains it: network errors are replaced by a fixed text and a kind. `New` refuses a key when the base URL is plain http to anything other than localhost, 127.0.0.1 or ::1. Redirects are never followed (a 3xx is an error), so the header is never sent to another address. The client never reads a key from a file or the environment; the command line reads `OBO_KEY` itself.

## What this does not do

- This client has no booking, payment or account function. Booking happens on the website, [One Booking Online](https://onebookingonline.com), through the links in each result.
- No automatic retries, no sleeping, no loops over dates or pages, no caching.
- It does not read keys or settings from files.

## Development

```bash
test -z "$(gofmt -l .)"
go vet ./...
go test -race ./...
```

The tests and the examples start a mock MCP server on 127.0.0.1 (`internal/mockmcp`) that answers from invented fixtures in `testdata/`. They never reach the real server. `examples/live/main.go` makes one real live price search: run it by hand only.

## Licence

MIT. See `LICENSE`.
