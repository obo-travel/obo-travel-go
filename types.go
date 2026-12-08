package obotravel

import (
	"encoding/json"
	"strconv"
)

// Result types describe the fields known today. Unknown fields are ignored,
// missing fields stay at their zero value, a field whose JSON type changes is
// left at its zero value, and every top level result keeps the untouched
// structured answer in Raw. New server fields never break your code: read
// them from Raw.

type rawSetter interface{ setRaw(json.RawMessage) }

// ToolResult is what CallTool returns.
type ToolResult struct {
	Name string
	// Structured is result.structuredContent, or the JSON object in the text
	// content when that is missing, or {}.
	Structured json.RawMessage
	// Text is the text content parts joined by newlines.
	Text string
	// CorrelationID is result._meta.correlation_id; quote it when you report
	// a problem.
	CorrelationID string
	// Raw is the whole JSON-RPC result object.
	Raw json.RawMessage
}

// Decode fills v from Structured.
func (r *ToolResult) Decode(v any) error { return json.Unmarshal(r.Structured, v) }

// ServerTool is one tool as tools/list describes it.
type ServerTool struct {
	Name        string          `json:"name"`
	Description string          `json:"description"`
	InputSchema json.RawMessage `json:"inputSchema"`
	Raw         json.RawMessage `json:"-"`
}

// InitializeResult is what Initialize returns.
type InitializeResult struct {
	ProtocolVersion string `json:"protocolVersion"`
	ServerInfo      struct {
		Name    string `json:"name"`
		Version string `json:"version"`
	} `json:"serverInfo"`
	Instructions string          `json:"instructions"`
	Capabilities json.RawMessage `json:"capabilities"`
	Raw          json.RawMessage `json:"-"`
}

// ---------------------------------------------------------------------------
// Helpers for optional arguments
// ---------------------------------------------------------------------------

// Bool returns a pointer to v, for arguments where false must be sent.
func Bool(v bool) *bool { return &v }

// Int returns a pointer to v, for arguments where 0 must be sent.
func Int(v int) *int { return &v }

// Float returns a pointer to v, for arguments where 0 must be sent.
func Float(v float64) *float64 { return &v }

// String returns a pointer to v.
func String(v string) *string { return &v }

// ---------------------------------------------------------------------------
// Shared argument parts
// ---------------------------------------------------------------------------

// RoomSpec is one room in a list of rooms.
type RoomSpec struct {
	Adults int `json:"adults"`
	// Children holds the age of each child in this room, 0 to 17.
	Children []int `json:"children,omitempty"`
}

// Rooms is either a number of rooms or one RoomSpec per room. Build it with
// RoomCount or RoomList.
type Rooms struct {
	count int
	list  []RoomSpec
}

// RoomCount asks for n rooms (1 to 8) with the same occupancy each.
func RoomCount(n int) *Rooms { return &Rooms{count: n} }

// RoomList gives the occupancy of each room.
func RoomList(rooms ...RoomSpec) *Rooms { return &Rooms{list: rooms} }

// MarshalJSON sends a number or a list.
func (r Rooms) MarshalJSON() ([]byte, error) {
	if r.list != nil {
		return json.Marshal(r.list)
	}
	return json.Marshal(r.count)
}

// Occupancy is shared by several tools. Adults and children are per room.
type Occupancy struct {
	// Adults per room, 1 to 8; 0 leaves it out (the server default is 2).
	Adults int `json:"adults,omitempty"`
	// Children per room, 0 to 4.
	Children *int `json:"children,omitempty"`
	// ChildrenAges holds the age of each child, 0 to 17.
	ChildrenAges []int  `json:"children_ages,omitempty"`
	Rooms        *Rooms `json:"rooms,omitempty"`
}

// ---------------------------------------------------------------------------
// Shared result parts
// ---------------------------------------------------------------------------

// Money is an amount in a currency.
type Money struct {
	Amount   float64 `json:"amount"`
	Currency string  `json:"currency"`
}

// String prints "300 USD".
func (m *Money) String() string {
	if m == nil {
		return ""
	}
	if m.Currency == "" {
		return formatAmount(m.Amount)
	}
	return formatAmount(m.Amount) + " " + m.Currency
}

func formatAmount(v float64) string { return strconv.FormatFloat(v, 'f', -1, 64) }

// ExtraCharge is a charge not in the total, such as a city tax paid at the property.
type ExtraCharge struct {
	Name      string `json:"name"`
	Amount    *Money `json:"amount"`
	PayableAt string `json:"payable_at"`
}

// Price is the price block used across results.
type Price struct {
	Total      *Money   `json:"total"`
	Nightly    *Money   `json:"nightly"`
	TotalUSD   *float64 `json:"total_usd"`
	NightlyUSD *float64 `json:"nightly_usd"`
	// TaxesIncluded and FeesIncluded are nil when unknown.
	TaxesIncluded  *bool         `json:"taxes_included"`
	FeesIncluded   *bool         `json:"fees_included"`
	ExtraCharges   []ExtraCharge `json:"extra_charges"`
	InclusionsNote string        `json:"inclusions_note"`
}

// Text prints the total, such as "300 USD", or "" when there is none.
func (p *Price) Text() string {
	if p == nil || p.Total == nil {
		return ""
	}
	return p.Total.String()
}

// Freshness says how old a price is.
type Freshness struct {
	QuotedAt   string   `json:"quoted_at"`
	AgeSeconds *float64 `json:"age_seconds"`
	// Source is "live" or "cache".
	Source string `json:"source"`
}

// GuestRating is a review score and the number of reviews.
type GuestRating struct {
	Score *float64 `json:"score"`
	Count *int     `json:"count"`
}

// HotelRef names a hotel.
type HotelRef struct {
	HotelID string `json:"hotel_id"`
	Name    string `json:"name"`
}

// Penalty is one step of a cancellation fee schedule.
type Penalty struct {
	From   string `json:"from"`
	Amount *Money `json:"amount"`
}

// Cancellation describes the cancellation terms of an offer.
type Cancellation struct {
	Kind       string    `json:"kind"`
	Deadline   string    `json:"deadline"`
	Label      string    `json:"label"`
	Penalties  []Penalty `json:"penalties"`
	Refundable *bool     `json:"refundable"`
}

// Payment says when an offer is paid: Timing is "pay_now" or
// "reserve_now_pay_later".
type Payment struct {
	Timing   string `json:"timing"`
	ChargeAt string `json:"charge_at"`
	Note     string `json:"note"`
}

// Availability: Status is "available", "on_request" or "limited".
type Availability struct {
	Status    string `json:"status"`
	RoomsLeft *int   `json:"rooms_left"`
}

// Recommendation explains why a result ranks where it does.
type Recommendation struct {
	Score   *float64 `json:"score"`
	Mode    string   `json:"mode"`
	Reasons []string `json:"reasons"`
}

// ---------------------------------------------------------------------------
// search_destinations (catalogue)
// ---------------------------------------------------------------------------

// SearchDestinationsArgs are the arguments of search_destinations.
type SearchDestinationsArgs struct {
	// Query is 2 to 80 characters in any language. Without it the answer
	// lists covered cities.
	Query string `json:"query,omitempty"`
	// Country is an ISO 3166-1 alpha-2 code.
	Country   string   `json:"country,omitempty"`
	Latitude  *float64 `json:"latitude,omitempty"`
	Longitude *float64 `json:"longitude,omitempty"`
	// Limit is 1 to 12, default 8.
	Limit int `json:"limit,omitempty"`
}

// DestinationCandidate is one place that matches.
type DestinationCandidate struct {
	DestinationID string `json:"destination_id"`
	Name          string `json:"name"`
	// Type is city, hotel, airport, landmark, region or neighbourhood.
	Type        string   `json:"type"`
	City        string   `json:"city"`
	Region      string   `json:"region"`
	Country     string   `json:"country"`
	CountryCode string   `json:"country_code"`
	Aliases     []string `json:"aliases"`
	Latitude    *float64 `json:"latitude"`
	Longitude   *float64 `json:"longitude"`
	DistanceKM  *float64 `json:"distance_km"`
	Confidence  *float64 `json:"confidence"`
	HotelCount  *int     `json:"hotel_count"`
	SearchURL   string   `json:"search_url"`
	HotelID     string   `json:"hotel_id"`
	Stars       *float64 `json:"stars"`
}

// DestinationSearch is the result of search_destinations.
type DestinationSearch struct {
	Query           string `json:"query"`
	TranslatedQuery string `json:"translated_query"`
	Incomplete      bool   `json:"incomplete"`
	// Candidates is filled from "destinations" when the server sent that list
	// instead (as it does when no query is given).
	Candidates []DestinationCandidate `json:"candidates"`
	Ambiguous  bool                   `json:"ambiguous"`
	Count      int                    `json:"count"`
	Note       string                 `json:"note"`
	Raw        json.RawMessage        `json:"-"`
}

func (r *DestinationSearch) setRaw(b json.RawMessage) { r.Raw = b }

// ---------------------------------------------------------------------------
// search_hotels (live)
// ---------------------------------------------------------------------------

// SearchHotelsArgs are the arguments of search_hotels. CheckIn and CheckOut
// are required, as YYYY-MM-DD, at most 30 nights apart.
type SearchHotelsArgs struct {
	CheckIn       string   `json:"check_in,omitempty"`
	CheckOut      string   `json:"check_out,omitempty"`
	Destination   string   `json:"destination,omitempty"`
	DestinationID string   `json:"destination_id,omitempty"`
	Latitude      *float64 `json:"latitude,omitempty"`
	Longitude     *float64 `json:"longitude,omitempty"`
	// MaxDistanceKM is 0.5 to 50.
	MaxDistanceKM float64 `json:"max_distance_km,omitempty"`
	// MinStars is 0 to 5.
	MinStars *int `json:"min_stars,omitempty"`
	// StarRatings holds star counts, each 1 to 5.
	StarRatings   []int    `json:"star_ratings,omitempty"`
	MaxTotalPrice float64  `json:"max_total_price,omitempty"`
	MinTotalPrice *float64 `json:"min_total_price,omitempty"`
	// GuestRatingMin is 0 to 10.
	GuestRatingMin *float64 `json:"guest_rating_min,omitempty"`
	// MealPlan is room_only, breakfast, half_board, full_board or all_inclusive.
	MealPlan       string   `json:"meal_plan,omitempty"`
	RefundableOnly *bool    `json:"refundable_only,omitempty"`
	HotelName      string   `json:"hotel_name,omitempty"`
	Brand          string   `json:"brand,omitempty"`
	Neighborhood   string   `json:"neighborhood,omitempty"`
	Amenities      []string `json:"amenities,omitempty"`
	Currency       string   `json:"currency,omitempty"`
	Country        string   `json:"country,omitempty"`
	// Sort is one of recommended (default), price_low_to_high,
	// price_high_to_low, rating, distance, luxury, value, price, stars.
	Sort string `json:"sort,omitempty"`
	// Limit is 1 to 30, default 15. One page per call.
	Limit int `json:"limit,omitempty"`
	// Offset is 0 to 1000. Pass NextOffset of the previous page yourself.
	Offset *int `json:"offset,omitempty"`
	Occupancy
}

// HotelResult is one hotel of a search.
type HotelResult struct {
	HotelID               string          `json:"hotel_id"`
	Name                  string          `json:"name"`
	Stars                 *float64        `json:"stars"`
	City                  string          `json:"city"`
	Country               string          `json:"country"`
	CountryCode           string          `json:"country_code"`
	DistanceKM            *float64        `json:"distance_km"`
	GuestRating           *GuestRating    `json:"guest_rating"`
	Price                 *Price          `json:"price"`
	Board                 string          `json:"board"`
	FreeCancellationUntil string          `json:"free_cancellation_until"`
	RefundableAvailable   *bool           `json:"refundable_available"`
	BreakfastAvailable    *bool           `json:"breakfast_available"`
	BookingURL            string          `json:"booking_url"`
	HotelURL              string          `json:"hotel_url"`
	PhotoURL              string          `json:"photo_url"`
	Freshness             *Freshness      `json:"freshness"`
	Recommendation        *Recommendation `json:"recommendation"`
}

// HotelSearch is the result of search_hotels.
type HotelSearch struct {
	Results []HotelResult `json:"results"`
	Total   *int          `json:"total"`
	Offset  *int          `json:"offset"`
	// NextOffset is nil on the last page.
	NextOffset            *int            `json:"next_offset"`
	Partial               bool            `json:"partial"`
	Freshness             *Freshness      `json:"freshness"`
	Currency              string          `json:"currency"`
	Nights                *int            `json:"nights"`
	AllResultsURL         string          `json:"all_results_url"`
	UnrecognizedArguments []string        `json:"unrecognized_arguments"`
	Raw                   json.RawMessage `json:"-"`
}

func (r *HotelSearch) setRaw(b json.RawMessage) { r.Raw = b }

// ---------------------------------------------------------------------------
// get_hotel_details (catalogue)
// ---------------------------------------------------------------------------

// GetHotelDetailsArgs are the arguments of get_hotel_details.
type GetHotelDetailsArgs struct {
	// HotelID comes from an earlier result; pass it back exactly as received.
	HotelID string `json:"hotel_id,omitempty"`
}

// HotelInfo holds the static details of a hotel.
type HotelInfo struct {
	HotelID     string       `json:"hotel_id"`
	Name        string       `json:"name"`
	Stars       *float64     `json:"stars"`
	GuestRating *GuestRating `json:"guest_rating"`
	Address     string       `json:"address"`
	Coordinates *struct {
		Lat *float64 `json:"lat"`
		Lng *float64 `json:"lng"`
	} `json:"coordinates"`
	Facilities   []string `json:"facilities"`
	Description  string   `json:"description"`
	ImageCount   *int     `json:"image_count"`
	CheckInTime  string   `json:"check_in_time"`
	CheckOutTime string   `json:"check_out_time"`
	Rooms        []struct {
		Name         string `json:"name"`
		MaxOccupancy *int   `json:"max_occupancy"`
	} `json:"rooms"`
	HotelURL string `json:"hotel_url"`
}

// HotelDetails is the result of get_hotel_details.
type HotelDetails struct {
	Hotel HotelInfo       `json:"hotel"`
	Note  string          `json:"note"`
	Raw   json.RawMessage `json:"-"`
}

func (r *HotelDetails) setRaw(b json.RawMessage) { r.Raw = b }

// ---------------------------------------------------------------------------
// get_hotel_offers (live)
// ---------------------------------------------------------------------------

// GetHotelOffersArgs are the arguments of get_hotel_offers.
type GetHotelOffersArgs struct {
	HotelID        string `json:"hotel_id,omitempty"`
	CheckIn        string `json:"check_in,omitempty"`
	CheckOut       string `json:"check_out,omitempty"`
	Currency       string `json:"currency,omitempty"`
	RefundableOnly *bool  `json:"refundable_only,omitempty"`
	MealPlan       string `json:"meal_plan,omitempty"`
	Occupancy
}

// RoomOffer is one bookable room offer. OfferID expires after about 30 minutes.
type RoomOffer struct {
	OfferID               string        `json:"offer_id"`
	Room                  string        `json:"room"`
	RoomName              string        `json:"room_name"`
	Board                 string        `json:"board"`
	MealPlan              string        `json:"meal_plan"`
	Price                 *Price        `json:"price"`
	Refundable            *bool         `json:"refundable"`
	FreeCancellationUntil string        `json:"free_cancellation_until"`
	Cancellation          *Cancellation `json:"cancellation"`
	Payment               *Payment      `json:"payment"`
	Availability          *Availability `json:"availability"`
	Freshness             *Freshness    `json:"freshness"`
	BookingURL            string        `json:"booking_url"`
}

// HotelOffers is the result of get_hotel_offers.
type HotelOffers struct {
	Hotel      *HotelRef   `json:"hotel"`
	Offers     []RoomOffer `json:"offers"`
	Available  bool        `json:"available"`
	BookingURL string      `json:"booking_url"`
	Freshness  *Freshness  `json:"freshness"`
	Summary    *struct {
		CheapestTotal           *Money `json:"cheapest_total"`
		CheapestRefundableTotal *Money `json:"cheapest_refundable_total"`
	} `json:"summary"`
	OfferExpiresAt string          `json:"offer_expires_at"`
	Raw            json.RawMessage `json:"-"`
}

func (r *HotelOffers) setRaw(b json.RawMessage) { r.Raw = b }

// ---------------------------------------------------------------------------
// get_offer_policies (live)
// ---------------------------------------------------------------------------

// GetOfferPoliciesArgs are the arguments of get_offer_policies.
type GetOfferPoliciesArgs struct {
	// OfferID is 24 hex characters from get_hotel_offers.
	OfferID  string `json:"offer_id,omitempty"`
	Currency string `json:"currency,omitempty"`
}

// PolicyPenalty is one step of a cancellation fee schedule. Kind is fixed,
// percent or nights.
type PolicyPenalty struct {
	From        string   `json:"from"`
	To          string   `json:"to"`
	Kind        string   `json:"kind"`
	FeeUSD      *float64 `json:"fee_usd"`
	FeePercent  *float64 `json:"fee_percent"`
	FeeNights   *float64 `json:"fee_nights"`
	Fee         *float64 `json:"fee"`
	FeeCurrency string   `json:"fee_currency"`
	FeeMoney    *Money   `json:"fee_money"`
}

// OfferPolicies is the result of get_offer_policies.
type OfferPolicies struct {
	OfferID        string    `json:"offer_id"`
	Hotel          *HotelRef `json:"hotel"`
	Room           string    `json:"room"`
	Board          string    `json:"board"`
	MealPlan       string    `json:"meal_plan"`
	CheckIn        string    `json:"check_in"`
	CheckOut       string    `json:"check_out"`
	Nights         *int      `json:"nights"`
	ConfirmedPrice *struct {
		TotalPrice    *float64 `json:"total_price"`
		PerNight      *float64 `json:"per_night"`
		Currency      string   `json:"currency"`
		TotalPriceUSD *float64 `json:"total_price_usd"`
		PerNightUSD   *float64 `json:"per_night_usd"`
	} `json:"confirmed_price"`
	Price                   *Price          `json:"price"`
	PriceChangedSinceSearch *bool           `json:"price_changed_since_search"`
	Currency                string          `json:"currency"`
	FreeCancellation        *bool           `json:"free_cancellation"`
	FreeCancellationUntil   string          `json:"free_cancellation_until"`
	Cancellation            *Cancellation   `json:"cancellation"`
	Penalties               []PolicyPenalty `json:"penalties"`
	Restrictions            []string        `json:"restrictions"`
	Payment                 *Payment        `json:"payment"`
	Note                    string          `json:"note"`
	BookingURL              string          `json:"booking_url"`
	Raw                     json.RawMessage `json:"-"`
}

func (r *OfferPolicies) setRaw(b json.RawMessage) { r.Raw = b }

// ---------------------------------------------------------------------------
// get_price_calendar (live)
// ---------------------------------------------------------------------------

// GetPriceCalendarArgs are the arguments of get_price_calendar.
type GetPriceCalendarArgs struct {
	HotelID string `json:"hotel_id,omitempty"`
	// StartDate is the first night, YYYY-MM-DD.
	StartDate string `json:"start_date,omitempty"`
	// EndDate is the last night, exclusive.
	EndDate  string `json:"end_date,omitempty"`
	Adults   int    `json:"adults,omitempty"`
	Currency string `json:"currency,omitempty"`
}

// PriceCalendar is the result of get_price_calendar.
type PriceCalendar struct {
	Hotel     *HotelRef `json:"hotel"`
	StartDate string    `json:"start_date"`
	EndDate   string    `json:"end_date"`
	Currency  string    `json:"currency"`
	// Nights maps a date to the nightly amount; nil when there is no price.
	Nights           map[string]*float64 `json:"nights"`
	NightsWithPrices *int                `json:"nights_with_prices"`
	CheapestNight    *struct {
		Date   string   `json:"date"`
		Amount *float64 `json:"amount"`
	} `json:"cheapest_night"`
	Freshness *Freshness      `json:"freshness"`
	Partial   bool            `json:"partial"`
	Raw       json.RawMessage `json:"-"`
}

func (r *PriceCalendar) setRaw(b json.RawMessage) { r.Raw = b }

// ---------------------------------------------------------------------------
// find_deals (live)
// ---------------------------------------------------------------------------

// FindDealsArgs are the arguments of find_deals.
type FindDealsArgs struct {
	Destination string `json:"destination,omitempty"`
	// Nights is 1 to 7, default 2.
	Nights   int    `json:"nights,omitempty"`
	Currency string `json:"currency,omitempty"`
	Occupancy
}

// Deal is one low priced short stay.
type Deal struct {
	CheckIn               string   `json:"check_in"`
	CheckOut              string   `json:"check_out"`
	HotelID               string   `json:"hotel_id"`
	Hotel                 string   `json:"hotel"`
	Stars                 *float64 `json:"stars"`
	Board                 string   `json:"board"`
	MealPlan              string   `json:"meal_plan"`
	FreeCancellationUntil string   `json:"free_cancellation_until"`
	Price                 *Price   `json:"price"`
	BookingURL            string   `json:"booking_url"`
}

// Deals is the result of find_deals.
type Deals struct {
	Destination string `json:"destination"`
	Nights      *int   `json:"nights"`
	Deals       []Deal `json:"deals"`
	// WindowsChecked holds the check-in dates the server looked at.
	WindowsChecked []string `json:"windows_checked"`
	// WindowsSkipped holds the check-in dates it could not check this time.
	WindowsSkipped []string        `json:"windows_skipped"`
	Currency       string          `json:"currency"`
	Partial        bool            `json:"partial"`
	Note           string          `json:"note"`
	Raw            json.RawMessage `json:"-"`
}

func (r *Deals) setRaw(b json.RawMessage) { r.Raw = b }

// ---------------------------------------------------------------------------
// plan_trips (live)
// ---------------------------------------------------------------------------

// PlanTripsArgs are the arguments of plan_trips. Budget is required, 50 to
// 100000, for the whole stay.
type PlanTripsArgs struct {
	Budget   float64 `json:"budget,omitempty"`
	Currency string  `json:"currency,omitempty"`
	// Travellers is 1 to 30, default 2.
	Travellers int   `json:"travellers,omitempty"`
	Children   *int  `json:"children,omitempty"`
	ChildAges  []int `json:"child_ages,omitempty"`
	// Rooms is 0 to 8; 0 lets the planner split the group.
	Rooms *int `json:"rooms,omitempty"`
	// Nights is 1 to 30, default 3.
	Nights int `json:"nights,omitempty"`
	// When is any, this_month, next_month, in_2_3_months, within_6_months
	// or within_12_months.
	When string `json:"when,omitempty"`
	// MinStars is 0, 3, 4 or 5.
	MinStars   *int  `json:"min_stars,omitempty"`
	FlexNights *bool `json:"flex_nights,omitempty"`
	// Board is any, breakfast, half_board or all_inclusive.
	Board          string `json:"board,omitempty"`
	RefundableOnly *bool  `json:"refundable_only,omitempty"`
	// Vibes holds words such as beach, ski, party, spa, adults_only.
	Vibes []string `json:"vibes,omitempty"`
	// Destinations holds at most 5 places.
	Destinations []string `json:"destinations,omitempty"`
	NearLat      *float64 `json:"near_lat,omitempty"`
	NearLng      *float64 `json:"near_lng,omitempty"`
	// RadiusKM is 25, 50, 150, 300 or 500.
	RadiusKM  int    `json:"radius_km,omitempty"`
	NearLabel string `json:"near_label,omitempty"`
	FreeText  string `json:"free_text,omitempty"`
}

// TripOffer is one stay that fits the budget.
type TripOffer struct {
	HotelID    string   `json:"hotel_id"`
	Name       string   `json:"name"`
	City       string   `json:"city"`
	Country    string   `json:"country"`
	CheckIn    string   `json:"check_in"`
	CheckOut   string   `json:"check_out"`
	TotalPrice *float64 `json:"total_price"`
	PerNight   *float64 `json:"per_night"`
	Price      *Price   `json:"price"`
	Leftover   *float64 `json:"leftover"`
	Currency   string   `json:"currency"`
	OverBudget bool     `json:"over_budget"`
	Why        string   `json:"why"`
	PhotoURL   string   `json:"photo_url"`
	BookingURL string   `json:"booking_url"`
}

// TripPlan is the result of plan_trips.
type TripPlan struct {
	// Budget is a Money object in current answers; older ones sent a number.
	Budget        json.RawMessage `json:"budget"`
	Offers        []TripOffer     `json:"offers"`
	PlannerURL    string          `json:"planner_url"`
	MinPriceFound *float64        `json:"min_price_found"`
	Relaxed       bool            `json:"relaxed"`
	Raw           json.RawMessage `json:"-"`
}

func (r *TripPlan) setRaw(b json.RawMessage) { r.Raw = b }

// ---------------------------------------------------------------------------
// get_trip_ideas (catalogue)
// ---------------------------------------------------------------------------

// GetTripIdeasArgs are the arguments of get_trip_ideas.
type GetTripIdeasArgs struct {
	// Theme is beach, city_break, luxury, budget, culture or family. Leave it
	// empty to list the themes.
	Theme string `json:"theme,omitempty"`
}

// TripIdea is one destination idea.
type TripIdea struct {
	City          string `json:"city"`
	Why           string `json:"why"`
	HotelsOnOBO   *int   `json:"hotels_on_obo"`
	SearchURL     string `json:"search_url"`
	DestinationID string `json:"destination_id"`
}

// TripIdeas is the result of get_trip_ideas.
type TripIdeas struct {
	Theme           string          `json:"theme"`
	Ideas           []TripIdea      `json:"ideas"`
	AvailableThemes []string        `json:"available_themes"`
	Raw             json.RawMessage `json:"-"`
}

func (r *TripIdeas) setRaw(b json.RawMessage) { r.Raw = b }

// ---------------------------------------------------------------------------
// list_brand_hotels (catalogue)
// ---------------------------------------------------------------------------

// ListBrandHotelsArgs are the arguments of list_brand_hotels.
type ListBrandHotelsArgs struct {
	Brand string `json:"brand,omitempty"`
	// Country is an ISO 3166 alpha-2 code or the English name.
	Country string `json:"country,omitempty"`
	// Region is europe, middle-east, asia-pacific, americas or africa.
	Region   string `json:"region,omitempty"`
	Currency string `json:"currency,omitempty"`
}

// BrandRegion is one region of a brand.
type BrandRegion struct {
	Region    string `json:"region"`
	Label     string `json:"label"`
	Hotels    *int   `json:"hotels"`
	Countries *int   `json:"countries"`
	FromPrice *Money `json:"from_price"`
}

// BrandCountry is one country of a brand.
type BrandCountry struct {
	Code      string          `json:"code"`
	Name      string          `json:"name"`
	Region    string          `json:"region"`
	Hotels    *int            `json:"hotels"`
	FromPrice *Money          `json:"from_price"`
	Cities    json.RawMessage `json:"cities"`
	URL       string          `json:"url"`
}

// BrandHotels is the result of list_brand_hotels.
type BrandHotels struct {
	Brand *struct {
		Name             string `json:"name"`
		Slug             string `json:"slug"`
		Family           string `json:"family"`
		HotelsOnOBO      *int   `json:"hotels_on_obo"`
		Countries        *int   `json:"countries"`
		HasWorldwidePage bool   `json:"has_worldwide_page"`
		WorldwidePageURL string `json:"worldwide_page_url"`
		IndexURL         string `json:"index_url"`
	} `json:"brand"`
	Threshold string         `json:"threshold"`
	FromPrice *Money         `json:"from_price"`
	Regions   []BrandRegion  `json:"regions"`
	Countries []BrandCountry `json:"countries"`
	Hotels    []struct {
		URL   string `json:"url"`
		Price *Money `json:"price"`
	} `json:"hotels"`
	URL      string          `json:"url"`
	Currency string          `json:"currency"`
	Raw      json.RawMessage `json:"-"`
}

func (r *BrandHotels) setRaw(b json.RawMessage) { r.Raw = b }

// ---------------------------------------------------------------------------
// compare_hotels (live)
// ---------------------------------------------------------------------------

// CompareHotelsArgs are the arguments of compare_hotels. HotelIDs holds 2 to 4 ids.
type CompareHotelsArgs struct {
	HotelIDs       []string `json:"hotel_ids,omitempty"`
	CheckIn        string   `json:"check_in,omitempty"`
	CheckOut       string   `json:"check_out,omitempty"`
	Currency       string   `json:"currency,omitempty"`
	RefundableOnly *bool    `json:"refundable_only,omitempty"`
	MealPlan       string   `json:"meal_plan,omitempty"`
	Latitude       *float64 `json:"latitude,omitempty"`
	Longitude      *float64 `json:"longitude,omitempty"`
	PointLabel     string   `json:"point_label,omitempty"`
	Occupancy
}

// ComparisonRow is one hotel of a comparison.
type ComparisonRow struct {
	HotelID                 string     `json:"hotel_id"`
	Available               bool       `json:"available"`
	Total                   *Money     `json:"total"`
	Nightly                 *Money     `json:"nightly"`
	TotalUSD                *float64   `json:"total_usd"`
	CheapestRefundableTotal *Money     `json:"cheapest_refundable_total"`
	CheapestOfferID         string     `json:"cheapest_offer_id"`
	BookingURL              string     `json:"booking_url"`
	Freshness               *Freshness `json:"freshness"`
}

// HotelComparison is the result of compare_hotels.
type HotelComparison struct {
	Comparison []ComparisonRow `json:"comparison"`
	// Winners maps a category such as "cheapest" to a hotel id.
	Winners         map[string]*string `json:"winners"`
	SharedAmenities []string           `json:"shared_amenities"`
	Raw             json.RawMessage    `json:"-"`
}

func (r *HotelComparison) setRaw(b json.RawMessage) { r.Raw = b }

// ---------------------------------------------------------------------------
// search_flexible_dates (live)
// ---------------------------------------------------------------------------

// SearchFlexibleDatesArgs are the arguments of search_flexible_dates. Give
// HotelID (hotel mode) or a destination.
type SearchFlexibleDatesArgs struct {
	EarliestCheckIn string `json:"earliest_check_in,omitempty"`
	LatestCheckOut  string `json:"latest_check_out,omitempty"`
	HotelID         string `json:"hotel_id,omitempty"`
	// HotelToken is the older name of HotelID.
	HotelToken    string `json:"hotel_token,omitempty"`
	Destination   string `json:"destination,omitempty"`
	DestinationID string `json:"destination_id,omitempty"`
	// Nights is 1 to 14, default 2.
	Nights        int     `json:"nights,omitempty"`
	Currency      string  `json:"currency,omitempty"`
	MaxTotalPrice float64 `json:"max_total_price,omitempty"`
	WeekendsOnly  *bool   `json:"weekends_only,omitempty"`
	// MinStars is 0 to 5.
	MinStars *int `json:"min_stars,omitempty"`
	// GuestRatingMin is 0 to 10.
	GuestRatingMin *float64 `json:"guest_rating_min,omitempty"`
	Occupancy
}

// FlexibleDateResult is one stay inside the window.
type FlexibleDateResult struct {
	CheckIn         string     `json:"check_in"`
	CheckOut        string     `json:"check_out"`
	Nights          *int       `json:"nights"`
	Price           *Price     `json:"price"`
	SavingsVsMedian *float64   `json:"savings_vs_median"`
	Hotel           *HotelRef  `json:"hotel"`
	SearchURL       string     `json:"search_url"`
	BookingURL      string     `json:"booking_url"`
	Freshness       *Freshness `json:"freshness"`
}

// FlexibleDates is the result of search_flexible_dates.
type FlexibleDates struct {
	Mode        string               `json:"mode"`
	Results     []FlexibleDateResult `json:"results"`
	MedianTotal *float64             `json:"median_total"`
	Freshness   *Freshness           `json:"freshness"`
	Partial     bool                 `json:"partial"`
	Raw         json.RawMessage      `json:"-"`
}

func (r *FlexibleDates) setRaw(b json.RawMessage) { r.Raw = b }

// ---------------------------------------------------------------------------
// find_cheapest_weekends (catalogue)
// ---------------------------------------------------------------------------

// FindCheapestWeekendsArgs are the arguments of find_cheapest_weekends.
type FindCheapestWeekendsArgs struct {
	Destination   string `json:"destination,omitempty"`
	DestinationID string `json:"destination_id,omitempty"`
	// Weeks is 1 to 26, default 12.
	Weeks    int    `json:"weeks,omitempty"`
	Currency string `json:"currency,omitempty"`
}

// Weekend is one upcoming weekend. Its price is indicative, from tracked
// prices: confirm it with a live search.
type Weekend struct {
	CheckIn   string   `json:"check_in"`
	CheckOut  string   `json:"check_out"`
	Label     string   `json:"label"`
	Price     *Price   `json:"price"`
	SavingPct *float64 `json:"saving_pct"`
	SearchURL string   `json:"search_url"`
}

// Weekends is the result of find_cheapest_weekends.
type Weekends struct {
	Destination string          `json:"destination"`
	Country     string          `json:"country"`
	Tracked     bool            `json:"tracked"`
	Weeks       *int            `json:"weeks"`
	Currency    string          `json:"currency"`
	Note        string          `json:"note"`
	Weekends    []Weekend       `json:"weekends"`
	Raw         json.RawMessage `json:"-"`
}

func (r *Weekends) setRaw(b json.RawMessage) { r.Raw = b }

// ---------------------------------------------------------------------------
// get_booking_link (catalogue)
// ---------------------------------------------------------------------------

// GetBookingLinkArgs are the arguments of get_booking_link.
type GetBookingLinkArgs struct {
	OfferID string `json:"offer_id,omitempty"`
	HotelID string `json:"hotel_id,omitempty"`
	// HotelToken is the older name of HotelID.
	HotelToken    string `json:"hotel_token,omitempty"`
	Destination   string `json:"destination,omitempty"`
	DestinationID string `json:"destination_id,omitempty"`
	CheckIn       string `json:"check_in,omitempty"`
	CheckOut      string `json:"check_out,omitempty"`
	Currency      string `json:"currency,omitempty"`
	// SourceContext is at most 40 characters of a to z, 0 to 9, "_", "." and
	// "-". Nil sends the client's default; a pointer to "" sends none.
	SourceContext *string `json:"source_context,omitempty"`
	Occupancy
}

// BookingLink is the result of get_booking_link. Pass URL on exactly as received.
type BookingLink struct {
	URL        string `json:"url"`
	ExpiresAt  string `json:"expires_at"`
	Revalidate bool   `json:"revalidate"`
	Link       *struct {
		URL        string `json:"url"`
		ExpiresAt  string `json:"expires_at"`
		Revalidate bool   `json:"revalidate"`
		RoomName   string `json:"room_name"`
		Note       string `json:"note"`
	} `json:"link"`
	Hotel *HotelRef `json:"hotel"`
	Offer *struct {
		OfferID string `json:"offer_id"`
	} `json:"offer"`
	// Destination is an object or a string, as the server sends it.
	Destination json.RawMessage `json:"destination"`
	Stay        json.RawMessage `json:"stay"`
	Raw         json.RawMessage `json:"-"`
}

func (r *BookingLink) setRaw(b json.RawMessage) { r.Raw = b }
