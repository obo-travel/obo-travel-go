package obotravel

import "context"

// Version is the version of this package.
const Version = "0.1.0"

// ToolNames are the 14 public tools this package has a method for.
var ToolNames = []string{
	"search_destinations",
	"search_hotels",
	"get_hotel_details",
	"get_hotel_offers",
	"get_offer_policies",
	"get_price_calendar",
	"find_deals",
	"plan_trips",
	"get_trip_ideas",
	"list_brand_hotels",
	"compare_hotels",
	"search_flexible_dates",
	"find_cheapest_weekends",
	"get_booking_link",
}

var liveTools = map[string]bool{
	"search_hotels":         true,
	"get_hotel_offers":      true,
	"get_offer_policies":    true,
	"get_price_calendar":    true,
	"find_deals":            true,
	"plan_trips":            true,
	"compare_hotels":        true,
	"search_flexible_dates": true,
}

// IsLiveTool reports whether a tool runs a live price search, which counts
// against the live limits. The other tools answer from data the site already
// holds (a landmark lookup in search_destinations can still count as one
// live call).
func IsLiveTool(name string) bool { return liveTools[name] }

// ---------------------------------------------------------------------------
// Catalogue tools: they answer from data the site already holds
// ---------------------------------------------------------------------------

// SearchDestinations finds places by name or point, each with a destination_id.
func (c *Client) SearchDestinations(ctx context.Context, args SearchDestinationsArgs) (*DestinationSearch, error) {
	out, err := callTyped[DestinationSearch](ctx, c, "search_destinations", args)
	if err != nil {
		return nil, err
	}
	if out.Candidates == nil {
		// Without a query the server lists covered cities under "destinations".
		var alt struct {
			Destinations []DestinationCandidate `json:"destinations"`
		}
		decodeLoose(out.Raw, &alt)
		out.Candidates = alt.Destinations
	}
	return out, nil
}

// GetHotelDetails returns the static details of one hotel.
func (c *Client) GetHotelDetails(ctx context.Context, args GetHotelDetailsArgs) (*HotelDetails, error) {
	return callTyped[HotelDetails](ctx, c, "get_hotel_details", args)
}

// GetTripIdeas returns destination ideas for a theme.
func (c *Client) GetTripIdeas(ctx context.Context, args GetTripIdeasArgs) (*TripIdeas, error) {
	return callTyped[TripIdeas](ctx, c, "get_trip_ideas", args)
}

// ListBrandHotels returns the hotels of one brand with from prices.
func (c *Client) ListBrandHotels(ctx context.Context, args ListBrandHotelsArgs) (*BrandHotels, error) {
	return callTyped[BrandHotels](ctx, c, "list_brand_hotels", args)
}

// FindCheapestWeekends returns the lowest priced upcoming weekends of a place.
// The totals are indicative, from tracked prices: confirm with SearchHotels.
func (c *Client) FindCheapestWeekends(ctx context.Context, args FindCheapestWeekendsArgs) (*Weekends, error) {
	return callTyped[Weekends](ctx, c, "find_cheapest_weekends", args)
}

// GetBookingLink returns a link to book on the website. Pass the URL on
// exactly as received. When args.SourceContext is nil the client's source
// context is sent (default "github-go"); a pointer to "" sends none.
func (c *Client) GetBookingLink(ctx context.Context, args GetBookingLinkArgs) (*BookingLink, error) {
	switch {
	case args.SourceContext == nil && c.sourceContext != "":
		sc := c.sourceContext
		args.SourceContext = &sc
	case args.SourceContext != nil && *args.SourceContext == "":
		args.SourceContext = nil
	}
	return callTyped[BookingLink](ctx, c, "get_booking_link", args)
}

// ---------------------------------------------------------------------------
// Live tools: each call runs a live price search and counts against the live
// limits
// ---------------------------------------------------------------------------

// SearchHotels is a live hotel search. One page per call: to get the next
// page, call it again yourself with Offset set to NextOffset.
func (c *Client) SearchHotels(ctx context.Context, args SearchHotelsArgs) (*HotelSearch, error) {
	return callTyped[HotelSearch](ctx, c, "search_hotels", args)
}

// GetHotelOffers returns the live room offers of one hotel. Offer ids expire
// after about 30 minutes.
func (c *Client) GetHotelOffers(ctx context.Context, args GetHotelOffersArgs) (*HotelOffers, error) {
	return callTyped[HotelOffers](ctx, c, "get_hotel_offers", args)
}

// GetOfferPolicies checks one offer live: confirmed price, cancellation and
// payment terms.
func (c *Client) GetOfferPolicies(ctx context.Context, args GetOfferPoliciesArgs) (*OfferPolicies, error) {
	return callTyped[OfferPolicies](ctx, c, "get_offer_policies", args)
}

// GetPriceCalendar returns live nightly prices of one hotel.
func (c *Client) GetPriceCalendar(ctx context.Context, args GetPriceCalendarArgs) (*PriceCalendar, error) {
	return callTyped[PriceCalendar](ctx, c, "get_price_calendar", args)
}

// FindDeals returns low priced short stays coming up in a place (live).
func (c *Client) FindDeals(ctx context.Context, args FindDealsArgs) (*Deals, error) {
	return callTyped[Deals](ctx, c, "find_deals", args)
}

// PlanTrips returns stays that fit a total budget (live).
func (c *Client) PlanTrips(ctx context.Context, args PlanTripsArgs) (*TripPlan, error) {
	return callTyped[TripPlan](ctx, c, "plan_trips", args)
}

// CompareHotels compares 2 to 4 hotels for the same stay (live).
func (c *Client) CompareHotels(ctx context.Context, args CompareHotelsArgs) (*HotelComparison, error) {
	return callTyped[HotelComparison](ctx, c, "compare_hotels", args)
}

// SearchFlexibleDates returns the lowest priced dates inside a window (live).
// The server picks the windows.
func (c *Client) SearchFlexibleDates(ctx context.Context, args SearchFlexibleDatesArgs) (*FlexibleDates, error) {
	return callTyped[FlexibleDates](ctx, c, "search_flexible_dates", args)
}

// callTyped runs a tool and decodes its structured result into a new T.
func callTyped[T any, P interface {
	*T
	rawSetter
}](ctx context.Context, c *Client, name string, args any) (*T, error) {
	out := P(new(T))
	if err := c.call(ctx, name, args, out); err != nil {
		return nil, err
	}
	return out, nil
}
