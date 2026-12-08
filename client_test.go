package obotravel_test

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"reflect"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	obotravel "github.com/obo-travel/obo-travel-go"
	"github.com/obo-travel/obo-travel-go/internal/mockmcp"
)

func startMock(t *testing.T) *mockmcp.Server {
	t.Helper()
	m := mockmcp.Start()
	t.Cleanup(m.Close)
	return m
}

func newClient(t *testing.T, m *mockmcp.Server, opts ...obotravel.Option) *obotravel.Client {
	t.Helper()
	c, err := obotravel.New(append([]obotravel.Option{obotravel.WithBaseURL(m.MCPURL())}, opts...)...)
	if err != nil {
		t.Fatalf("New: %v", err)
	}
	return c
}

// onlyRequest returns the single recorded request and fails when there is
// not exactly one.
func onlyRequest(t *testing.T, m *mockmcp.Server) mockmcp.Request {
	t.Helper()
	reqs := m.Requests()
	if len(reqs) != 1 {
		t.Fatalf("want exactly 1 request, got %d", len(reqs))
	}
	return reqs[0]
}

// argumentsOf returns params.arguments of a tools/call request.
func argumentsOf(t *testing.T, req mockmcp.Request, tool string) map[string]any {
	t.Helper()
	if req.Body["jsonrpc"] != "2.0" || req.Body["method"] != "tools/call" {
		t.Fatalf("not a tools/call request: %v", req.Body)
	}
	if _, ok := req.Body["id"].(float64); !ok {
		t.Fatalf("request has no numeric id: %v", req.Body)
	}
	params, _ := req.Body["params"].(map[string]any)
	if params["name"] != tool {
		t.Fatalf("tool name %v, want %s", params["name"], tool)
	}
	args, ok := params["arguments"].(map[string]any)
	if !ok {
		t.Fatalf("arguments are not an object: %v", params["arguments"])
	}
	return args
}

// canned starts a server that answers every request with one fixed answer.
func canned(t *testing.T, status int, header map[string]string, body string) (*httptest.Server, *int) {
	t.Helper()
	var mu sync.Mutex
	count := 0
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		mu.Lock()
		count++
		mu.Unlock()
		for k, v := range header {
			w.Header().Set(k, v)
		}
		w.WriteHeader(status)
		_, _ = w.Write([]byte(body))
	}))
	t.Cleanup(srv.Close)
	return srv, &count
}

func toolAnswer(structured string) string {
	return `{"jsonrpc":"2.0","id":1,"result":{"content":[{"type":"text","text":"see structuredContent"}],"structuredContent":` +
		structured + `,"isError":false,"_meta":{"correlation_id":"corr_test"}}}`
}

// ---------------------------------------------------------------------------
// Every tool method
// ---------------------------------------------------------------------------

func TestEveryToolMethod(t *testing.T) {
	ctx := context.Background()
	cases := []struct {
		tool  string
		call  func(c *obotravel.Client) (any, error)
		args  map[string]any
		check func(t *testing.T, res any)
	}{
		{
			tool: "search_destinations",
			call: func(c *obotravel.Client) (any, error) {
				return c.SearchDestinations(ctx, obotravel.SearchDestinationsArgs{Query: "Lisbon", Limit: 3})
			},
			args: map[string]any{"query": "Lisbon", "limit": 3.0},
			check: func(t *testing.T, res any) {
				r := res.(*obotravel.DestinationSearch)
				if len(r.Candidates) != 2 || r.Candidates[0].DestinationID != "d_example_lisbon" || r.Candidates[1].HotelID != "h_example_001" {
					t.Errorf("candidates: %+v", r.Candidates)
				}
			},
		},
		{
			tool: "search_hotels",
			call: func(c *obotravel.Client) (any, error) {
				return c.SearchHotels(ctx, obotravel.SearchHotelsArgs{
					Destination: "Lisbon", CheckIn: "2027-05-12", CheckOut: "2027-05-15",
					Occupancy: obotravel.Occupancy{Adults: 2, Rooms: obotravel.RoomCount(1)},
				})
			},
			args: map[string]any{"destination": "Lisbon", "check_in": "2027-05-12", "check_out": "2027-05-15", "adults": 2.0, "rooms": 1.0},
			check: func(t *testing.T, res any) {
				r := res.(*obotravel.HotelSearch)
				if len(r.Results) != 2 || r.Results[0].Price.Text() != "300 USD" || r.NextOffset != nil {
					t.Errorf("results: %+v", r)
				}
				if r.Results[1].GuestRating != nil || r.Results[1].Freshness.QuotedAt != "" || r.Results[1].Freshness.AgeSeconds != nil {
					t.Errorf("nulls were not kept as zero values: %+v", r.Results[1])
				}
				if *r.Results[0].GuestRating.Score != 8.5 || r.Results[0].Recommendation.Reasons[0] == "" {
					t.Errorf("nested fields: %+v", r.Results[0])
				}
			},
		},
		{
			tool: "get_hotel_details",
			call: func(c *obotravel.Client) (any, error) {
				return c.GetHotelDetails(ctx, obotravel.GetHotelDetailsArgs{HotelID: "h_example_001"})
			},
			args: map[string]any{"hotel_id": "h_example_001"},
			check: func(t *testing.T, res any) {
				r := res.(*obotravel.HotelDetails)
				if r.Hotel.Name != "Harbour View Hotel" || len(r.Hotel.Rooms) != 2 || *r.Hotel.Coordinates.Lat != 38.7 {
					t.Errorf("hotel: %+v", r.Hotel)
				}
			},
		},
		{
			tool: "get_hotel_offers",
			call: func(c *obotravel.Client) (any, error) {
				return c.GetHotelOffers(ctx, obotravel.GetHotelOffersArgs{HotelID: "h_example_001", CheckIn: "2027-05-12", CheckOut: "2027-05-15", Currency: "EUR"})
			},
			args: map[string]any{"hotel_id": "h_example_001", "check_in": "2027-05-12", "check_out": "2027-05-15", "currency": "EUR"},
			check: func(t *testing.T, res any) {
				r := res.(*obotravel.HotelOffers)
				if len(r.Offers) != 2 {
					t.Fatalf("offers: %+v", r.Offers)
				}
				o := r.Offers[0]
				if o.OfferID != "0123456789abcdef01234567" || o.Payment.Timing != "reserve_now_pay_later" || o.Cancellation.Penalties[0].Amount.Amount != 100 {
					t.Errorf("offer: %+v", o)
				}
				if *o.Price.TaxesIncluded || o.Price.ExtraCharges[0].Amount.Currency != "EUR" || r.Offers[1].Price.TaxesIncluded != nil {
					t.Errorf("price block: %+v", o.Price)
				}
				if *r.Offers[1].Availability.RoomsLeft != 2 || r.Summary.CheapestTotal.Amount != 300 {
					t.Errorf("availability or summary: %+v", r)
				}
			},
		},
		{
			tool: "get_offer_policies",
			call: func(c *obotravel.Client) (any, error) {
				return c.GetOfferPolicies(ctx, obotravel.GetOfferPoliciesArgs{OfferID: "0123456789abcdef01234567"})
			},
			args: map[string]any{"offer_id": "0123456789abcdef01234567"},
			check: func(t *testing.T, res any) {
				r := res.(*obotravel.OfferPolicies)
				if *r.ConfirmedPrice.TotalPrice != 300 || r.Penalties[0].Kind != "percent" || *r.PriceChangedSinceSearch || r.Restrictions[0] == "" {
					t.Errorf("policies: %+v", r)
				}
			},
		},
		{
			tool: "get_price_calendar",
			call: func(c *obotravel.Client) (any, error) {
				return c.GetPriceCalendar(ctx, obotravel.GetPriceCalendarArgs{HotelID: "h_example_001", StartDate: "2027-05-01", EndDate: "2027-05-05"})
			},
			args: map[string]any{"hotel_id": "h_example_001", "start_date": "2027-05-01", "end_date": "2027-05-05"},
			check: func(t *testing.T, res any) {
				r := res.(*obotravel.PriceCalendar)
				if len(r.Nights) != 4 || *r.Nights["2027-05-03"] != 90 || r.Nights["2027-05-04"] != nil || r.CheapestNight.Date != "2027-05-03" {
					t.Errorf("calendar: %+v", r)
				}
			},
		},
		{
			tool: "find_deals",
			call: func(c *obotravel.Client) (any, error) {
				return c.FindDeals(ctx, obotravel.FindDealsArgs{Destination: "Lisbon", Nights: 2})
			},
			args: map[string]any{"destination": "Lisbon", "nights": 2.0},
			check: func(t *testing.T, res any) {
				r := res.(*obotravel.Deals)
				if len(r.Deals) == 0 || r.Deals[0].Hotel != "Harbour View Hotel" || len(r.WindowsChecked) != 2 || r.WindowsSkipped[0] != "2027-05-26" {
					t.Errorf("deals: %+v", r)
				}
			},
		},
		{
			tool: "plan_trips",
			call: func(c *obotravel.Client) (any, error) {
				return c.PlanTrips(ctx, obotravel.PlanTripsArgs{Budget: 1000, Vibes: []string{"beach"}, MinStars: obotravel.Int(0)})
			},
			args: map[string]any{"budget": 1000.0, "vibes": []any{"beach"}, "min_stars": 0.0},
			check: func(t *testing.T, res any) {
				r := res.(*obotravel.TripPlan)
				var budget obotravel.Money
				if err := json.Unmarshal(r.Budget, &budget); err != nil || budget.Amount != 1000 {
					t.Errorf("budget: %s", r.Budget)
				}
				if len(r.Offers) == 0 || *r.Offers[0].Leftover != 760 || r.PlannerURL == "" {
					t.Errorf("plan: %+v", r)
				}
			},
		},
		{
			tool: "get_trip_ideas",
			call: func(c *obotravel.Client) (any, error) {
				return c.GetTripIdeas(ctx, obotravel.GetTripIdeasArgs{})
			},
			args: map[string]any{},
			check: func(t *testing.T, res any) {
				r := res.(*obotravel.TripIdeas)
				if len(r.Ideas) != 1 || !slices.Equal(r.AvailableThemes, []string{"city_break", "beach", "family"}) {
					t.Errorf("ideas: %+v", r)
				}
			},
		},
		{
			tool: "list_brand_hotels",
			call: func(c *obotravel.Client) (any, error) {
				return c.ListBrandHotels(ctx, obotravel.ListBrandHotelsArgs{Brand: "Example Collection", Region: "europe"})
			},
			args: map[string]any{"brand": "Example Collection", "region": "europe"},
			check: func(t *testing.T, res any) {
				r := res.(*obotravel.BrandHotels)
				if r.Brand.Slug != "example-collection" || r.FromPrice.String() != "80 USD" || r.Countries[0].Code != "PT" || len(r.Hotels) == 0 {
					t.Errorf("brand: %+v", r)
				}
			},
		},
		{
			tool: "compare_hotels",
			call: func(c *obotravel.Client) (any, error) {
				return c.CompareHotels(ctx, obotravel.CompareHotelsArgs{HotelIDs: []string{"h_example_001", "h_example_002"}, CheckIn: "2027-05-12", CheckOut: "2027-05-15"})
			},
			args: map[string]any{"hotel_ids": []any{"h_example_001", "h_example_002"}, "check_in": "2027-05-12", "check_out": "2027-05-15"},
			check: func(t *testing.T, res any) {
				r := res.(*obotravel.HotelComparison)
				if len(r.Comparison) != 2 || r.Comparison[1].CheapestRefundableTotal != nil || *r.Winners["cheapest"] != "h_example_002" {
					t.Errorf("comparison: %+v", r)
				}
			},
		},
		{
			tool: "search_flexible_dates",
			call: func(c *obotravel.Client) (any, error) {
				return c.SearchFlexibleDates(ctx, obotravel.SearchFlexibleDatesArgs{HotelID: "h_example_001", EarliestCheckIn: "2027-05-01", LatestCheckOut: "2027-05-31", Nights: 3})
			},
			args: map[string]any{"hotel_id": "h_example_001", "earliest_check_in": "2027-05-01", "latest_check_out": "2027-05-31", "nights": 3.0},
			check: func(t *testing.T, res any) {
				r := res.(*obotravel.FlexibleDates)
				if r.Mode != "hotel" || len(r.Results) == 0 || *r.Results[0].SavingsVsMedian != 30 || *r.MedianTotal != 330 {
					t.Errorf("flexible: %+v", r)
				}
			},
		},
		{
			tool: "find_cheapest_weekends",
			call: func(c *obotravel.Client) (any, error) {
				return c.FindCheapestWeekends(ctx, obotravel.FindCheapestWeekendsArgs{Destination: "Lisbon", Weeks: 8})
			},
			args: map[string]any{"destination": "Lisbon", "weeks": 8.0},
			check: func(t *testing.T, res any) {
				r := res.(*obotravel.Weekends)
				if r.Destination != "Lisbon" || r.Country != "Portugal" || len(r.Weekends) < 2 || r.Weekends[0].Price.Text() != "180 USD" {
					t.Errorf("weekends: %+v", r)
				}
			},
		},
		{
			tool: "get_booking_link",
			call: func(c *obotravel.Client) (any, error) {
				return c.GetBookingLink(ctx, obotravel.GetBookingLinkArgs{OfferID: "0123456789abcdef01234567"})
			},
			args: map[string]any{"offer_id": "0123456789abcdef01234567", "source_context": "github-go"},
			check: func(t *testing.T, res any) {
				r := res.(*obotravel.BookingLink)
				if r.URL != r.Link.URL || r.Offer.OfferID == "" || string(r.Destination) != "null" || !r.Revalidate {
					t.Errorf("link: %+v", r)
				}
			},
		},
	}

	seen := map[string]bool{}
	for _, tc := range cases {
		t.Run(tc.tool, func(t *testing.T) {
			m := startMock(t)
			c := newClient(t, m)
			res, err := tc.call(c)
			if err != nil {
				t.Fatalf("call: %v", err)
			}
			got := argumentsOf(t, onlyRequest(t, m), tc.tool)
			if !reflect.DeepEqual(got, tc.args) {
				t.Errorf("arguments\n got %v\nwant %v", got, tc.args)
			}
			tc.check(t, res)
			raw := reflect.ValueOf(res).Elem().FieldByName("Raw").Bytes()
			fixture, _ := mockmcp.Fixture(tc.tool)
			var a, b any
			_ = json.Unmarshal(raw, &a)
			_ = json.Unmarshal(fixture, &b)
			if !reflect.DeepEqual(a, b) {
				t.Errorf("Raw is not the structured answer")
			}
		})
		seen[tc.tool] = true
	}
	for _, name := range obotravel.ToolNames {
		if !seen[name] {
			t.Errorf("no test case for %s", name)
		}
	}
}

func TestUnsetArgumentsLeftOutAndExplicitZeroSent(t *testing.T) {
	m := startMock(t)
	c := newClient(t, m)
	ctx := context.Background()

	if _, err := c.SearchHotels(ctx, obotravel.SearchHotelsArgs{CheckIn: "2027-05-12", CheckOut: "2027-05-15"}); err != nil {
		t.Fatal(err)
	}
	got := argumentsOf(t, onlyRequest(t, m), "search_hotels")
	want := map[string]any{"check_in": "2027-05-12", "check_out": "2027-05-15"}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("unset arguments were sent: %v", got)
	}

	m.Reset()
	_, err := c.SearchHotels(ctx, obotravel.SearchHotelsArgs{
		CheckIn: "2027-05-12", CheckOut: "2027-05-15",
		RefundableOnly: obotravel.Bool(false), MinStars: obotravel.Int(0), Offset: obotravel.Int(0),
		Latitude: obotravel.Float(0), Longitude: obotravel.Float(0),
		Occupancy: obotravel.Occupancy{Children: obotravel.Int(0)},
	})
	if err != nil {
		t.Fatal(err)
	}
	got = argumentsOf(t, onlyRequest(t, m), "search_hotels")
	for _, k := range []string{"refundable_only", "min_stars", "offset", "latitude", "longitude", "children"} {
		if _, ok := got[k]; !ok {
			t.Errorf("explicit zero %s was left out: %v", k, got)
		}
	}
	if got["refundable_only"] != false || got["min_stars"] != 0.0 {
		t.Errorf("explicit values: %v", got)
	}
}

func TestRoomsAsList(t *testing.T) {
	m := startMock(t)
	c := newClient(t, m)
	_, err := c.GetHotelOffers(context.Background(), obotravel.GetHotelOffersArgs{
		HotelID: "h_example_001", CheckIn: "2027-05-12", CheckOut: "2027-05-15",
		Occupancy: obotravel.Occupancy{Rooms: obotravel.RoomList(
			obotravel.RoomSpec{Adults: 2, Children: []int{7}},
			obotravel.RoomSpec{Adults: 1},
		)},
	})
	if err != nil {
		t.Fatal(err)
	}
	got := argumentsOf(t, onlyRequest(t, m), "get_hotel_offers")["rooms"]
	want := []any{map[string]any{"adults": 2.0, "children": []any{7.0}}, map[string]any{"adults": 1.0}}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("rooms: %v", got)
	}
}

func TestSourceContext(t *testing.T) {
	ctx := context.Background()
	cases := []struct {
		name string
		opts []obotravel.Option
		arg  *string
		want any // nil means left out
	}{
		{"default", nil, nil, "github-go"},
		{"client override", []obotravel.Option{obotravel.WithSourceContext("my-app")}, nil, "my-app"},
		{"client off", []obotravel.Option{obotravel.WithSourceContext("")}, nil, nil},
		{"call override", nil, obotravel.String("call.ctx"), "call.ctx"},
		{"call off", nil, obotravel.String(""), nil},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			m := startMock(t)
			c := newClient(t, m, tc.opts...)
			if _, err := c.GetBookingLink(ctx, obotravel.GetBookingLinkArgs{HotelID: "h_example_001", SourceContext: tc.arg}); err != nil {
				t.Fatal(err)
			}
			got, present := argumentsOf(t, onlyRequest(t, m), "get_booking_link")["source_context"]
			if tc.want == nil && present {
				t.Errorf("source_context sent: %v", got)
			}
			if tc.want != nil && got != tc.want {
				t.Errorf("source_context %v, want %v", got, tc.want)
			}
		})
	}

	// Only get_booking_link sends it.
	m := startMock(t)
	c := newClient(t, m)
	if _, err := c.FindCheapestWeekends(ctx, obotravel.FindCheapestWeekendsArgs{Destination: "Lisbon"}); err != nil {
		t.Fatal(err)
	}
	if _, ok := argumentsOf(t, onlyRequest(t, m), "find_cheapest_weekends")["source_context"]; ok {
		t.Error("source_context sent by another tool")
	}
}

// ---------------------------------------------------------------------------
// Protocol methods and the generic path
// ---------------------------------------------------------------------------

func TestProtocolMethods(t *testing.T) {
	m := startMock(t)
	c := newClient(t, m)
	ctx := context.Background()

	info, err := c.Initialize(ctx, "")
	if err != nil || info.ProtocolVersion != "2025-06-18" || info.ServerInfo.Name != "obo-travel-mock" || info.Instructions == "" {
		t.Fatalf("initialize: %+v, %v", info, err)
	}
	params := onlyRequest(t, m).Body["params"].(map[string]any)
	if params["protocolVersion"] != "2025-06-18" || params["clientInfo"].(map[string]any)["name"] != "obo-travel-go" {
		t.Errorf("initialize params: %v", params)
	}

	m.Reset()
	if err := c.Ping(ctx); err != nil {
		t.Fatalf("ping: %v", err)
	}
	if onlyRequest(t, m).Body["method"] != "ping" {
		t.Error("ping method")
	}

	m.Reset()
	tools, err := c.ListTools(ctx)
	if err != nil || len(tools) != 14 || len(tools[0].InputSchema) == 0 || tools[0].Description == "" {
		t.Fatalf("tools/list: %d tools, %v", len(tools), err)
	}
	onlyRequest(t, m)

	m.Reset()
	if err := c.Notify(ctx, "notifications/initialized"); err != nil {
		t.Fatalf("notification: %v", err)
	}
	if _, hasID := onlyRequest(t, m).Body["id"]; hasID {
		t.Error("a notification must not carry an id")
	}
}

func TestBundledToolNamesMatchToolsList(t *testing.T) {
	data, err := mockmcp.Fixture("tools_list")
	if err != nil {
		t.Fatal(err)
	}
	var list struct {
		Tools []struct {
			Name string `json:"name"`
		} `json:"tools"`
	}
	if err := json.Unmarshal(data, &list); err != nil {
		t.Fatal(err)
	}
	var names []string
	for _, tool := range list.Tools {
		names = append(names, tool.Name)
	}
	got := slices.Sorted(slices.Values(obotravel.ToolNames))
	slices.Sort(names)
	if len(names) != 14 || !slices.Equal(got, names) {
		t.Errorf("bundled %v\nserver  %v", got, names)
	}
}

func TestCallTool(t *testing.T) {
	m := startMock(t)
	c := newClient(t, m)
	ctx := context.Background()

	res, err := c.CallTool(ctx, "get_trip_ideas", map[string]any{"theme": "beach"})
	if err != nil {
		t.Fatal(err)
	}
	if res.CorrelationID != "corr_mock_0001" || res.Name != "get_trip_ideas" || res.Text == "" {
		t.Errorf("result: %+v", res)
	}
	var ideas obotravel.TripIdeas
	if err := res.Decode(&ideas); err != nil || ideas.Theme != "city_break" {
		t.Errorf("decode: %+v %v", ideas, err)
	}
	if got := argumentsOf(t, onlyRequest(t, m), "get_trip_ideas"); got["theme"] != "beach" {
		t.Errorf("arguments: %v", got)
	}

	m.Reset()
	if _, err := c.CallTool(ctx, "get_trip_ideas", nil); err != nil {
		t.Fatal(err)
	}
	if got := argumentsOf(t, onlyRequest(t, m), "get_trip_ideas"); len(got) != 0 {
		t.Errorf("nil arguments sent as %v", got)
	}

	m.Reset()
	for _, bad := range []any{[]int{1}, "text", 3, map[string]any{"f": func() {}}} {
		_, err := c.CallTool(ctx, "get_trip_ideas", bad)
		var te *obotravel.TransportError
		if !errors.As(err, &te) || te.Code != obotravel.CodeInvalidArguments || te.Retryable {
			t.Errorf("bad arguments %T: %v", bad, err)
		}
	}
	if n := len(m.Requests()); n != 0 {
		t.Errorf("bad arguments sent %d requests", n)
	}
}

func TestStructuredFromTextWhenMissing(t *testing.T) {
	body := `{"jsonrpc":"2.0","id":1,"result":{"content":[{"type":"text","text":"{\"theme\":\"beach\",\"ideas\":[{\"city\":\"Faro\"}]}"}],"isError":false}}`
	srv, _ := canned(t, 200, map[string]string{"Content-Type": "application/json"}, body)
	c, _ := obotravel.New(obotravel.WithBaseURL(srv.URL))
	ideas, err := c.GetTripIdeas(context.Background(), obotravel.GetTripIdeasArgs{})
	if err != nil || ideas.Theme != "beach" || ideas.Ideas[0].City != "Faro" {
		t.Fatalf("%+v %v", ideas, err)
	}
}

func TestUnknownAndMissingFieldsAreTolerated(t *testing.T) {
	structured := `{"results":[{"hotel_id":"h1","name":"X","stars":"four","new_field":{"a":1},"price":{"total":{"amount":10,"currency":"USD"}}}],"brand_new":true}`
	srv, _ := canned(t, 200, nil, toolAnswer(structured))
	c, _ := obotravel.New(obotravel.WithBaseURL(srv.URL))
	res, err := c.SearchHotels(context.Background(), obotravel.SearchHotelsArgs{CheckIn: "2027-05-12", CheckOut: "2027-05-13"})
	if err != nil {
		t.Fatal(err)
	}
	h := res.Results[0]
	if h.HotelID != "h1" || (h.Stars != nil && *h.Stars != 0) || h.Price.Text() != "10 USD" || res.Freshness != nil || res.Total != nil {
		t.Errorf("result: %+v", h)
	}
	if !strings.Contains(string(res.Raw), "brand_new") || !strings.Contains(string(res.Raw), "new_field") {
		t.Errorf("Raw lost unknown fields: %s", res.Raw)
	}

	srv2, _ := canned(t, 200, nil, toolAnswer(`{}`))
	c2, _ := obotravel.New(obotravel.WithBaseURL(srv2.URL))
	empty, err := c2.GetHotelOffers(context.Background(), obotravel.GetHotelOffersArgs{})
	if err != nil || len(empty.Offers) != 0 || empty.Hotel != nil {
		t.Errorf("empty answer: %+v %v", empty, err)
	}
}

func TestSearchDestinationsWithoutQueryReadsDestinations(t *testing.T) {
	srv, _ := canned(t, 200, nil, toolAnswer(`{"destinations":[{"destination_id":"d1","name":"Faro"}],"count":1}`))
	c, _ := obotravel.New(obotravel.WithBaseURL(srv.URL))
	res, err := c.SearchDestinations(context.Background(), obotravel.SearchDestinationsArgs{Country: "PT"})
	if err != nil || len(res.Candidates) != 1 || res.Candidates[0].Name != "Faro" {
		t.Fatalf("%+v %v", res, err)
	}
}

func TestHeaders(t *testing.T) {
	m := startMock(t)
	c := newClient(t, m)
	if err := c.Ping(context.Background()); err != nil {
		t.Fatal(err)
	}
	h := onlyRequest(t, m).Header
	if h.Get("Content-Type") != "application/json" || h.Get("User-Agent") != "obo-travel-go/"+obotravel.Version {
		t.Errorf("headers: %v", h)
	}
	if _, ok := h["X-Obo-Key"]; ok {
		t.Error("a key header was sent without a key")
	}

	m.Reset()
	c = newClient(t, m, obotravel.WithUserAgent("my-tool/1.0"))
	_ = c.Ping(context.Background())
	if ua := onlyRequest(t, m).Header.Get("User-Agent"); ua != "my-tool/1.0" {
		t.Errorf("user agent %q", ua)
	}
}

func TestConcurrentCalls(t *testing.T) {
	m := startMock(t)
	c := newClient(t, m)
	var wg sync.WaitGroup
	errs := make(chan error, 8)
	for range 8 {
		wg.Add(1)
		go func() {
			defer wg.Done()
			_, err := c.GetTripIdeas(context.Background(), obotravel.GetTripIdeasArgs{})
			errs <- err
		}()
	}
	wg.Wait()
	close(errs)
	for err := range errs {
		if err != nil {
			t.Error(err)
		}
	}
	ids := map[any]bool{}
	for _, r := range m.Requests() {
		ids[r.Body["id"]] = true
	}
	if len(ids) != 8 {
		t.Errorf("request ids are not unique: %v", ids)
	}
}

func TestNewValidates(t *testing.T) {
	for _, opts := range [][]obotravel.Option{
		{obotravel.WithBaseURL("ftp://example.com/mcp")},
		{obotravel.WithBaseURL("not a url")},
		{obotravel.WithTimeout(0)},
		{obotravel.WithTimeout(-time.Second)},
		{obotravel.WithMaxResponseBytes(0)},
	} {
		if _, err := obotravel.New(opts...); err == nil {
			t.Errorf("New accepted %v", opts)
		}
	}
	c, err := obotravel.New()
	if err != nil || c.BaseURL() != obotravel.DefaultBaseURL || c.SourceContext() != "github-go" || c.HasAPIKey() {
		t.Errorf("defaults: %v %v", c, err)
	}
}

func TestErrorTypesWorkWithErrorsAs(t *testing.T) {
	var err error = fmt.Errorf("wrapped: %w", &obotravel.ToolError{Code: "X"})
	var te *obotravel.ToolError
	if !errors.As(err, &te) || te.Code != "X" {
		t.Error("ToolError through errors.As")
	}
	err = fmt.Errorf("wrapped: %w", &obotravel.TransportError{Code: obotravel.CodeTimeout})
	var tr *obotravel.TransportError
	if !errors.As(err, &tr) || !errors.Is(err, context.DeadlineExceeded) {
		t.Error("TransportError through errors.As and errors.Is")
	}
}
