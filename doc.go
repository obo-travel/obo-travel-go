// Package obotravel is a client for the OBO Travel public MCP server, a read
// only hotel search service run by One Booking Online.
//
// It has one method for each of the 14 public search tools, plus CallTool,
// ListTools, Initialize and Ping. Every method takes a context.Context and
// sends exactly one HTTP request: nothing is sent twice, nothing waits,
// nothing loops over dates or pages, and redirects are never followed.
//
// Catalogue tools (SearchDestinations, GetHotelDetails, GetTripIdeas,
// ListBrandHotels, FindCheapestWeekends, GetBookingLink) answer from data the
// site already holds. Live tools (SearchHotels, GetHotelOffers,
// GetOfferPolicies, GetPriceCalendar, FindDeals, PlanTrips, CompareHotels,
// SearchFlexibleDates) run a live price search and count against the live
// limits.
//
// Failed calls return a *ToolError (the tool answered with an error) or a
// *TransportError (HTTP, network, JSON or JSON-RPC). Use errors.As to tell
// them apart.
//
// This client has no booking, payment or account function. Results carry
// links to the website (booking_url, hotel_url, search_url, planner_url):
// pass them on exactly as received.
package obotravel
