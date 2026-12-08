package obotravel_test

import (
	"context"
	"errors"
	"fmt"

	obotravel "github.com/obo-travel/obo-travel-go"
	"github.com/obo-travel/obo-travel-go/internal/mockmcp"
)

// The examples run against the in-repo mock server, which answers from the
// invented fixtures in testdata. Real answers differ.

func Example() {
	mock := mockmcp.Start()
	defer mock.Close()

	client, err := obotravel.New(obotravel.WithBaseURL(mock.MCPURL()))
	if err != nil {
		panic(err)
	}
	ctx := context.Background()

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
	// Output:
	// Lisbon d_example_lisbon
	// 2027-05-14 to 2027-05-16 180 USD
	// 2027-05-21 to 2027-05-23 200 USD
}

func ExampleClient_GetTripIdeas() {
	mock := mockmcp.Start()
	defer mock.Close()
	client, _ := obotravel.New(obotravel.WithBaseURL(mock.MCPURL()))

	ideas, err := client.GetTripIdeas(context.Background(), obotravel.GetTripIdeasArgs{Theme: "city_break"})
	if err != nil {
		panic(err)
	}
	for _, idea := range ideas.Ideas {
		fmt.Printf("%s: %s\n", idea.City, idea.Why)
	}
	// Output:
	// Lisbon: Walkable old town and river views.
}

func ExampleClient_GetBookingLink() {
	mock := mockmcp.Start()
	defer mock.Close()
	client, _ := obotravel.New(obotravel.WithBaseURL(mock.MCPURL()))

	link, err := client.GetBookingLink(context.Background(), obotravel.GetBookingLinkArgs{
		HotelID:  "h_example_001",
		CheckIn:  "2027-05-12",
		CheckOut: "2027-05-15",
	})
	if err != nil {
		panic(err)
	}
	// Pass the link on exactly as received.
	fmt.Println(link.Link.RoomName, link.ExpiresAt)
	// Output:
	// Double Room 2027-05-01T10:30:00Z
}

func ExampleToolError() {
	mock := mockmcp.Start()
	defer mock.Close()
	mock.SetMode(mockmcp.RateLimited)
	client, _ := obotravel.New(obotravel.WithBaseURL(mock.MCPURL()))

	_, err := client.GetHotelDetails(context.Background(), obotravel.GetHotelDetailsArgs{HotelID: "h_example_001"})
	var toolErr *obotravel.ToolError
	if errors.As(err, &toolErr) {
		// Nothing calls again by itself: deciding whether and when is yours.
		fmt.Println(toolErr.Code, toolErr.Retryable, toolErr.RetryAfter)
	}
	// Output:
	// RATE_LIMITED true 30s
}
