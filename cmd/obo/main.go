// Command obo is a command line for the public search tools of the OBO
// Travel MCP server. Booking happens on the website, through the links it
// prints.
//
// Usage:
//
//	obo [-base-url URL] [-json] COMMAND [flags] [arguments]
//
// The optional personal key comes from the OBO_KEY environment variable or
// the -key flag. It is sent in the X-OBO-Key header and never printed.
//
// Exit codes: 0 ok, 1 tool or transport error, 2 usage.
package main

import (
	"context"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"slices"
	"strconv"
	"strings"
	"text/tabwriter"

	obotravel "github.com/obo-travel/obo-travel-go"
)

const liveNote = "live price search, counts against the live limits"

func main() {
	os.Exit(run(context.Background(), os.Args[1:], os.Getenv, os.Stdout, os.Stderr))
}

// common holds the flags every command accepts.
type common struct {
	baseURL string
	key     string
	json    bool
}

func (c *common) register(fs *flag.FlagSet) {
	fs.StringVar(&c.baseURL, "base-url", c.baseURL, "MCP endpoint")
	fs.StringVar(&c.key, "key", c.key, "optional personal key (better: the OBO_KEY environment variable)")
	fs.BoolVar(&c.json, "json", c.json, "print the structured result as JSON")
}

type command struct {
	name    string
	summary string
	usage   string
	live    bool
	flags   func(fs *flag.FlagSet) action
}

var errUsage = errors.New("usage")

func commands() []command {
	return []command{
		{name: "destinations", summary: "find destinations by name", usage: "QUERY", flags: destinationsCmd},
		{name: "weekends", summary: "lowest priced upcoming weekends (indicative, from tracked prices)", usage: "DESTINATION", flags: weekendsCmd},
		{name: "ideas", summary: "destination ideas for a theme", flags: ideasCmd},
		{name: "brand", summary: "hotels of one brand with from prices", usage: "BRAND", flags: brandCmd},
		{name: "details", summary: "static details of a hotel", usage: "HOTEL_ID", flags: detailsCmd},
		{name: "link", summary: "a link to book on the website", flags: linkCmd},
		{name: "tools", summary: "list the tools the server offers", flags: toolsCmd},
		{name: "search", summary: "hotels with prices: " + liveNote, usage: "DESTINATION", live: true, flags: searchCmd},
		{name: "offers", summary: "room offers of one hotel: " + liveNote, usage: "HOTEL_ID", live: true, flags: offersCmd},
		{name: "calendar", summary: "nightly prices of one hotel: " + liveNote, usage: "HOTEL_ID", live: true, flags: calendarCmd},
	}
}

func topUsage(w io.Writer) {
	fmt.Fprintln(w, "Usage: obo [-base-url URL] [-json] COMMAND [flags] [arguments]")
	fmt.Fprintln(w, "")
	fmt.Fprintln(w, "Command line for the public search tools of the OBO Travel MCP server.")
	fmt.Fprintln(w, "Booking happens on the website, through the links it prints.")
	fmt.Fprintln(w, "")
	fmt.Fprintln(w, "Commands:")
	tw := tabwriter.NewWriter(w, 0, 4, 2, ' ', 0)
	for _, c := range commands() {
		fmt.Fprintf(tw, "  %s\t%s\n", c.name, c.summary)
	}
	_ = tw.Flush()
	fmt.Fprintln(w, "")
	fmt.Fprintln(w, "The optional personal key comes from OBO_KEY or -key; it is never printed.")
	fmt.Fprintln(w, "Run 'obo COMMAND -h' for the flags of a command.")
}

// parseInterleaved parses flags that come before, between or after the
// positional arguments, and returns the positional ones.
func parseInterleaved(fs *flag.FlagSet, args []string) ([]string, error) {
	var positional []string
	rest := args
	for len(rest) > 0 {
		if err := fs.Parse(rest); err != nil {
			return nil, err
		}
		rest = fs.Args()
		if len(rest) > 0 {
			positional = append(positional, rest[0])
			rest = rest[1:]
		}
	}
	return positional, nil
}

// run is the whole command line; main only wires it to the process.
func run(ctx context.Context, args []string, getenv func(string) string, stdout, stderr io.Writer) int {
	opts := common{baseURL: obotravel.DefaultBaseURL}
	top := flag.NewFlagSet("obo", flag.ContinueOnError)
	top.SetOutput(stderr)
	opts.register(top)
	version := top.Bool("version", false, "print the version")
	top.Usage = func() { topUsage(stderr) }
	if err := top.Parse(args); err != nil {
		if errors.Is(err, flag.ErrHelp) {
			return 0
		}
		return 2
	}
	if *version {
		fmt.Fprintln(stdout, "obo-travel-go "+obotravel.Version)
		return 0
	}
	if top.NArg() == 0 {
		topUsage(stderr)
		return 2
	}
	name := top.Arg(0)
	var cmd *command
	for _, c := range commands() {
		if c.name == name {
			cmd = &c
			break
		}
	}
	if cmd == nil {
		fmt.Fprintf(stderr, "obo: unknown command %q\n\n", name)
		topUsage(stderr)
		return 2
	}

	fs := flag.NewFlagSet("obo "+cmd.name, flag.ContinueOnError)
	fs.SetOutput(stderr)
	opts.register(fs)
	action := cmd.flags(fs)
	fs.Usage = func() {
		fmt.Fprintf(stderr, "Usage: obo %s [flags] %s\n\n", cmd.name, cmd.usage)
		fmt.Fprintf(stderr, "%s.\n", strings.ToUpper(cmd.summary[:1])+cmd.summary[1:])
		if cmd.live {
			fmt.Fprintln(stderr, "Each call runs a "+liveNote+".")
		}
		fmt.Fprintln(stderr, "")
		fs.PrintDefaults()
	}
	positional, err := parseInterleaved(fs, top.Args()[1:])
	if err != nil {
		if errors.Is(err, flag.ErrHelp) {
			return 0
		}
		return 2
	}

	key := opts.key
	if key == "" {
		key = getenv("OBO_KEY")
	}
	client, err := obotravel.New(obotravel.WithBaseURL(opts.baseURL), obotravel.WithAPIKey(key))
	if err != nil {
		fmt.Fprintln(stderr, "obo: "+err.Error())
		return 2
	}
	if err := action(ctx, client, positional, stdout, opts.json); err != nil {
		if errors.Is(err, errUsage) {
			fs.Usage()
			return 2
		}
		fmt.Fprintln(stderr, errorLine(err))
		return 1
	}
	return 0
}

// errorLine is the one line printed for a failed call: the code, the
// message and the retry hint. It never holds the key: the errors of the
// client do not carry it.
func errorLine(err error) string {
	var te *obotravel.ToolError
	var tr *obotravel.TransportError
	var code, message string
	var retryable bool
	var after float64
	switch {
	case errors.As(err, &te):
		code, message, retryable, after = te.Code, te.Message, te.Retryable, te.RetryAfter.Seconds()
	case errors.As(err, &tr):
		code, message, retryable, after = tr.Code, tr.Message, tr.Retryable, tr.RetryAfter.Seconds()
	default:
		return "error: " + err.Error()
	}
	line := fmt.Sprintf("error: %s: %s", code, message)
	switch {
	case retryable && after > 0:
		line += fmt.Sprintf(" (retryable: the server suggests waiting %g seconds)", after)
	case retryable:
		line += " (retryable: you may call again later)"
	default:
		line += " (not retryable: change the request)"
	}
	if te != nil && te.SuggestedAction != "" {
		line += "\nhint: " + te.SuggestedAction
	}
	return line
}

func printJSON(out io.Writer, raw json.RawMessage) error {
	var v any
	if err := json.Unmarshal(raw, &v); err != nil {
		_, err = out.Write(append(raw, '\n'))
		return err
	}
	enc := json.NewEncoder(out)
	enc.SetIndent("", "  ")
	enc.SetEscapeHTML(false)
	return enc.Encode(v)
}

func indentLink(out io.Writer, link string) {
	if link != "" {
		fmt.Fprintln(out, "    "+link)
	}
}

func stars(v *float64) string {
	if v == nil {
		return "no stars"
	}
	return fmt.Sprintf("%g stars", *v)
}

// action runs one command against the client.
type action = func(ctx context.Context, c *obotravel.Client, args []string, out io.Writer, asJSON bool) error

func destinationsCmd(fs *flag.FlagSet) action {
	country := fs.String("country", "", "ISO 3166-1 alpha-2 country code")
	limit := fs.Int("limit", 0, "1 to 12")
	return func(ctx context.Context, c *obotravel.Client, args []string, out io.Writer, asJSON bool) error {
		if len(args) != 1 {
			return errUsage
		}
		res, err := c.SearchDestinations(ctx, obotravel.SearchDestinationsArgs{Query: args[0], Country: *country, Limit: *limit})
		if err != nil {
			return err
		}
		if asJSON {
			return printJSON(out, res.Raw)
		}
		for _, d := range res.Candidates {
			fmt.Fprintf(out, "%s  %s (%s, %s)\n", d.DestinationID, d.Name, d.Type, d.CountryCode)
			indentLink(out, d.SearchURL)
		}
		if len(res.Candidates) == 0 {
			fmt.Fprintln(out, "No destinations found.")
		}
		return nil
	}
}

func weekendsCmd(fs *flag.FlagSet) action {
	weeks := fs.Int("weeks", 0, "1 to 26 (server default 12)")
	currency := fs.String("currency", "", "ISO 4217 code")
	return func(ctx context.Context, c *obotravel.Client, args []string, out io.Writer, asJSON bool) error {
		if len(args) != 1 {
			return errUsage
		}
		res, err := c.FindCheapestWeekends(ctx, obotravel.FindCheapestWeekendsArgs{Destination: args[0], Weeks: *weeks, Currency: *currency})
		if err != nil {
			return err
		}
		if asJSON {
			return printJSON(out, res.Raw)
		}
		for _, w := range res.Weekends {
			fmt.Fprintf(out, "%s to %s  %s  %s\n", w.CheckIn, w.CheckOut, w.Price.Text(), w.Label)
			indentLink(out, w.SearchURL)
		}
		if len(res.Weekends) == 0 {
			fmt.Fprintln(out, "No weekends found.")
		} else {
			fmt.Fprintln(out, "Indicative totals from tracked prices: confirm with a live search.")
		}
		return nil
	}
}

func ideasCmd(fs *flag.FlagSet) action {
	theme := fs.String("theme", "", "beach, city_break, luxury, budget, culture or family")
	return func(ctx context.Context, c *obotravel.Client, args []string, out io.Writer, asJSON bool) error {
		if len(args) != 0 {
			return errUsage
		}
		res, err := c.GetTripIdeas(ctx, obotravel.GetTripIdeasArgs{Theme: *theme})
		if err != nil {
			return err
		}
		if asJSON {
			return printJSON(out, res.Raw)
		}
		for _, i := range res.Ideas {
			fmt.Fprintf(out, "%s: %s\n", i.City, i.Why)
			indentLink(out, i.SearchURL)
		}
		if len(res.Ideas) == 0 && len(res.AvailableThemes) > 0 {
			fmt.Fprintln(out, "Themes: "+strings.Join(res.AvailableThemes, ", "))
		}
		return nil
	}
}

func brandCmd(fs *flag.FlagSet) action {
	country := fs.String("country", "", "ISO 3166 alpha-2 code or English name")
	region := fs.String("region", "", "europe, middle-east, asia-pacific, americas or africa")
	currency := fs.String("currency", "", "ISO 4217 code")
	return func(ctx context.Context, c *obotravel.Client, args []string, out io.Writer, asJSON bool) error {
		if len(args) != 1 {
			return errUsage
		}
		res, err := c.ListBrandHotels(ctx, obotravel.ListBrandHotelsArgs{Brand: args[0], Country: *country, Region: *region, Currency: *currency})
		if err != nil {
			return err
		}
		if asJSON {
			return printJSON(out, res.Raw)
		}
		if res.Brand != nil {
			fmt.Fprintf(out, "%s  from %s\n", res.Brand.Name, res.FromPrice.String())
		}
		for _, h := range res.Hotels {
			fmt.Fprintf(out, "%s  %s\n", h.Price.String(), h.URL)
		}
		return nil
	}
}

func detailsCmd(fs *flag.FlagSet) action {
	return func(ctx context.Context, c *obotravel.Client, args []string, out io.Writer, asJSON bool) error {
		if len(args) != 1 {
			return errUsage
		}
		res, err := c.GetHotelDetails(ctx, obotravel.GetHotelDetailsArgs{HotelID: args[0]})
		if err != nil {
			return err
		}
		if asJSON {
			return printJSON(out, res.Raw)
		}
		fmt.Fprintf(out, "%s (%s)\n", res.Hotel.Name, stars(res.Hotel.Stars))
		if res.Hotel.Address != "" {
			fmt.Fprintln(out, res.Hotel.Address)
		}
		if len(res.Hotel.Facilities) > 0 {
			fmt.Fprintln(out, "Facilities: "+strings.Join(res.Hotel.Facilities, ", "))
		}
		indentLink(out, res.Hotel.HotelURL)
		return nil
	}
}

func linkCmd(fs *flag.FlagSet) action {
	var a obotravel.GetBookingLinkArgs
	fs.StringVar(&a.OfferID, "offer-id", "", "offer id from offers")
	fs.StringVar(&a.HotelID, "hotel-id", "", "hotel id")
	fs.StringVar(&a.Destination, "destination", "", "destination name")
	fs.StringVar(&a.DestinationID, "destination-id", "", "destination id")
	fs.StringVar(&a.CheckIn, "check-in", "", "YYYY-MM-DD")
	fs.StringVar(&a.CheckOut, "check-out", "", "YYYY-MM-DD")
	fs.IntVar(&a.Adults, "adults", 0, "adults per room, 1 to 8")
	rooms := fs.Int("rooms", 0, "number of rooms, 1 to 8")
	children := fs.Int("children", -1, "children per room, 0 to 4")
	ages := fs.String("children-ages", "", "ages of the children, comma separated, each 0 to 17")
	fs.StringVar(&a.Currency, "currency", "", "ISO 4217 code")
	return func(ctx context.Context, c *obotravel.Client, args []string, out io.Writer, asJSON bool) error {
		if len(args) != 0 {
			return errUsage
		}
		if *rooms > 0 {
			a.Rooms = obotravel.RoomCount(*rooms)
		}
		if *children >= 0 {
			a.Children = obotravel.Int(*children)
		}
		if *ages != "" {
			for _, part := range strings.Split(*ages, ",") {
				age, err := strconv.Atoi(strings.TrimSpace(part))
				if err != nil {
					return errUsage
				}
				a.ChildrenAges = append(a.ChildrenAges, age)
			}
		}
		res, err := c.GetBookingLink(ctx, a)
		if err != nil {
			return err
		}
		if asJSON {
			return printJSON(out, res.Raw)
		}
		fmt.Fprintln(out, res.URL)
		if res.ExpiresAt != "" {
			fmt.Fprintln(out, "expires at "+res.ExpiresAt)
		}
		return nil
	}
}

func toolsCmd(fs *flag.FlagSet) action {
	return func(ctx context.Context, c *obotravel.Client, args []string, out io.Writer, asJSON bool) error {
		if len(args) != 0 {
			return errUsage
		}
		tools, err := c.ListTools(ctx)
		if err != nil {
			return err
		}
		if asJSON {
			raws := make([]json.RawMessage, len(tools))
			for i, t := range tools {
				raws[i] = t.Raw
			}
			all, _ := json.Marshal(raws)
			return printJSON(out, all)
		}
		tw := tabwriter.NewWriter(out, 0, 4, 2, ' ', 0)
		for _, t := range tools {
			kind := "catalogue"
			if obotravel.IsLiveTool(t.Name) {
				kind = "live"
			}
			fmt.Fprintf(tw, "%s\t%s\n", t.Name, kind)
		}
		return tw.Flush()
	}
}

func searchCmd(fs *flag.FlagSet) action {
	var a obotravel.SearchHotelsArgs
	fs.StringVar(&a.CheckIn, "check-in", "", "YYYY-MM-DD (required)")
	fs.StringVar(&a.CheckOut, "check-out", "", "YYYY-MM-DD (required)")
	fs.IntVar(&a.Adults, "adults", 0, "adults per room, 1 to 8")
	rooms := fs.Int("rooms", 0, "number of rooms, 1 to 8")
	fs.StringVar(&a.Currency, "currency", "", "ISO 4217 code")
	minStars := fs.Int("min-stars", -1, "0 to 5")
	refundable := fs.Bool("refundable-only", false, "only rates with free cancellation")
	fs.StringVar(&a.Sort, "sort", "", "recommended, price_low_to_high, rating, distance and more")
	fs.IntVar(&a.Limit, "limit", 0, "1 to 30")
	offset := fs.Int("offset", -1, "0 to 1000; pass next_offset of the previous page")
	return func(ctx context.Context, c *obotravel.Client, args []string, out io.Writer, asJSON bool) error {
		if len(args) != 1 || a.CheckIn == "" || a.CheckOut == "" {
			return errUsage
		}
		a.Destination = args[0]
		if *rooms > 0 {
			a.Rooms = obotravel.RoomCount(*rooms)
		}
		if *minStars >= 0 {
			a.MinStars = obotravel.Int(*minStars)
		}
		if *refundable {
			a.RefundableOnly = obotravel.Bool(true)
		}
		if *offset >= 0 {
			a.Offset = obotravel.Int(*offset)
		}
		res, err := c.SearchHotels(ctx, a)
		if err != nil {
			return err
		}
		if asJSON {
			return printJSON(out, res.Raw)
		}
		for _, h := range res.Results {
			fmt.Fprintf(out, "%s  %s (%s)  %s\n", h.HotelID, h.Name, stars(h.Stars), h.Price.Text())
			indentLink(out, h.BookingURL)
		}
		if len(res.Results) == 0 {
			fmt.Fprintln(out, "No hotels found.")
		}
		if res.NextOffset != nil {
			fmt.Fprintf(out, "More results: add -offset %d\n", *res.NextOffset)
		}
		return nil
	}
}

func offersCmd(fs *flag.FlagSet) action {
	var a obotravel.GetHotelOffersArgs
	fs.StringVar(&a.CheckIn, "check-in", "", "YYYY-MM-DD (required)")
	fs.StringVar(&a.CheckOut, "check-out", "", "YYYY-MM-DD (required)")
	fs.IntVar(&a.Adults, "adults", 0, "adults per room, 1 to 8")
	fs.StringVar(&a.Currency, "currency", "", "ISO 4217 code")
	return func(ctx context.Context, c *obotravel.Client, args []string, out io.Writer, asJSON bool) error {
		if len(args) != 1 || a.CheckIn == "" || a.CheckOut == "" {
			return errUsage
		}
		a.HotelID = args[0]
		res, err := c.GetHotelOffers(ctx, a)
		if err != nil {
			return err
		}
		if asJSON {
			return printJSON(out, res.Raw)
		}
		for _, o := range res.Offers {
			room := o.RoomName
			if room == "" {
				room = o.Room
			}
			fmt.Fprintf(out, "%s  %s  %s  %s\n", o.OfferID, room, o.Board, o.Price.Text())
			indentLink(out, o.BookingURL)
		}
		if len(res.Offers) == 0 {
			fmt.Fprintln(out, "No offers found.")
		}
		return nil
	}
}

func calendarCmd(fs *flag.FlagSet) action {
	var a obotravel.GetPriceCalendarArgs
	fs.StringVar(&a.StartDate, "start", "", "first night, YYYY-MM-DD (required)")
	fs.StringVar(&a.EndDate, "end", "", "last night, exclusive, YYYY-MM-DD")
	fs.IntVar(&a.Adults, "adults", 0, "adults, 1 to 8")
	fs.StringVar(&a.Currency, "currency", "", "ISO 4217 code")
	return func(ctx context.Context, c *obotravel.Client, args []string, out io.Writer, asJSON bool) error {
		if len(args) != 1 || a.StartDate == "" {
			return errUsage
		}
		a.HotelID = args[0]
		res, err := c.GetPriceCalendar(ctx, a)
		if err != nil {
			return err
		}
		if asJSON {
			return printJSON(out, res.Raw)
		}
		dates := make([]string, 0, len(res.Nights))
		for d := range res.Nights {
			dates = append(dates, d)
		}
		slices.Sort(dates)
		for _, d := range dates {
			if v := res.Nights[d]; v != nil {
				fmt.Fprintf(out, "%s  %g %s\n", d, *v, res.Currency)
			} else {
				fmt.Fprintf(out, "%s  no price\n", d)
			}
		}
		return nil
	}
}
