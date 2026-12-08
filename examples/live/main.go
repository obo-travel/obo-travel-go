// Run this by hand only: it is a live price search and counts against the live limits.
//
// It finds a destination, runs one live hotel search for it and prints the
// first results with their links. Nothing here calls again or waits.
//
//	go run ./examples/live
package main

import (
	"context"
	"errors"
	"fmt"
	"os"
	"time"

	obotravel "github.com/obo-travel/obo-travel-go"
)

func main() {
	// The personal key is optional: without it the limits count per address.
	client, err := obotravel.New(obotravel.WithAPIKey(os.Getenv("OBO_KEY")))
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(2)
	}
	ctx := context.Background()

	places, err := client.SearchDestinations(ctx, obotravel.SearchDestinationsArgs{Query: "Lisbon"})
	if err != nil {
		fail(err)
	}
	if len(places.Candidates) == 0 {
		fmt.Println("No destination found.")
		return
	}
	place := places.Candidates[0]

	checkIn := time.Now().AddDate(0, 2, 0)
	found, err := client.SearchHotels(ctx, obotravel.SearchHotelsArgs{
		DestinationID: place.DestinationID,
		CheckIn:       checkIn.Format(time.DateOnly),
		CheckOut:      checkIn.AddDate(0, 0, 3).Format(time.DateOnly),
		Limit:         5,
		Occupancy:     obotravel.Occupancy{Adults: 2},
	})
	if err != nil {
		fail(err)
	}
	for _, h := range found.Results {
		fmt.Printf("%s  %s\n    %s\n", h.Name, h.Price.Text(), h.BookingURL)
	}
}

func fail(err error) {
	var te *obotravel.ToolError
	var tr *obotravel.TransportError
	switch {
	case errors.As(err, &te) && te.Retryable:
		fmt.Fprintf(os.Stderr, "%v (you may try again later, server hint %s)\n", err, te.RetryAfter)
	case errors.As(err, &tr) && tr.Retryable:
		fmt.Fprintf(os.Stderr, "%v (you may try again later, server hint %s)\n", err, tr.RetryAfter)
	default:
		fmt.Fprintln(os.Stderr, err)
	}
	os.Exit(1)
}
