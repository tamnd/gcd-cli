package gcd

import (
	"context"
	"strconv"

	"github.com/tamnd/any-cli/kit"
	"github.com/tamnd/any-cli/kit/errs"
)

// domain.go exposes gcd as a kit Domain.
//
// A multi-domain host enables this driver with:
//
//	import _ "github.com/tamnd/gcd-cli/gcd"
//
// The standalone gcd binary uses cli.NewApp which calls Domain{}.Register.
func init() { kit.Register(Domain{}) }

// Domain is the GCD driver. It carries no state; the per-run client is
// built by the factory Register hands kit.
type Domain struct{}

// Info describes the scheme and identity.
func (Domain) Info() kit.DomainInfo {
	return kit.DomainInfo{
		Scheme:  "gcd",
		Aliases: []string{"comics"},
		Hosts:   []string{Host, "comics.org"},
		Identity: kit.Identity{
			Binary: "gcd",
			Short:  "Query the Grand Comics Database",
			Long: `gcd turns comics.org into a fast, scriptable command line.

Search over 250,000 comic series, look up publishers and issue lists —
all from the open GCD JSON API, no API key required.

Quick start:
  gcd search batman                   search for Batman series
  gcd search "spider-man" -t issue    search issues
  gcd series 34                       DC's Batman series details
  gcd issues 34 -n 20                 first 20 issues of Batman
  gcd publisher 78                    DC Comics publisher info`,
			Site: Host,
			Repo: "https://github.com/tamnd/gcd-cli",
		},
	}
}

// Register installs the client factory and all operations onto app.
func (Domain) Register(app *kit.App) {
	app.SetClient(newClient)

	// search: search series (default), issues, or publishers
	kit.Handle(app, kit.OpMeta{
		Name:    "search",
		Group:   "lookup",
		Summary: "Search the Grand Comics Database",
		Args: []kit.Arg{
			{Name: "query", Help: "search query"},
		},
	}, searchOp)

	// series: full detail for one series by ID
	kit.Handle(app, kit.OpMeta{
		Name:    "series",
		Group:   "lookup",
		Single:  true,
		Summary: "Fetch series details by GCD series ID",
		Args: []kit.Arg{
			{Name: "id", Help: "numeric GCD series ID"},
		},
	}, seriesOp)

	// issues: list issues for a series
	kit.Handle(app, kit.OpMeta{
		Name:    "issues",
		Group:   "lookup",
		List:    true,
		Summary: "List issues for a GCD series",
		Args: []kit.Arg{
			{Name: "series-id", Help: "numeric GCD series ID"},
		},
	}, issuesOp)

	// publisher: full detail for one publisher by ID
	kit.Handle(app, kit.OpMeta{
		Name:    "publisher",
		Group:   "lookup",
		Single:  true,
		Summary: "Fetch publisher details by GCD publisher ID",
		Args: []kit.Arg{
			{Name: "id", Help: "numeric GCD publisher ID"},
		},
	}, publisherOp)
}

// newClient builds a *Client from the kit-resolved config.
func newClient(_ context.Context, cfg kit.Config) (any, error) {
	c := DefaultConfig()
	if cfg.UserAgent != "" {
		c.UserAgent = cfg.UserAgent
	}
	if cfg.Rate > 0 {
		c.Rate = cfg.Rate
	}
	if cfg.Retries > 0 {
		c.Retries = cfg.Retries
	}
	if cfg.Timeout > 0 {
		c.Timeout = cfg.Timeout
	}
	return NewClient(c), nil
}

// ---- input structs ----

type searchInput struct {
	Query  string  `kit:"arg"  help:"search query"`
	Type   string  `kit:"flag" help:"entity type: series, issue, publisher" default:"series"`
	Limit  int     `kit:"flag,inherit" help:"max results"`
	Page   int     `kit:"flag" help:"result page (1-indexed)" default:"1"`
	Client *Client `kit:"inject"`
}

type seriesInput struct {
	ID     string  `kit:"arg"    help:"numeric GCD series ID"`
	Client *Client `kit:"inject"`
}

type issuesInput struct {
	SeriesID string  `kit:"arg"    help:"numeric GCD series ID"`
	Limit    int     `kit:"flag,inherit" help:"max issues to show"`
	Page     int     `kit:"flag"   help:"page number (1-indexed)" default:"1"`
	Client   *Client `kit:"inject"`
}

type publisherInput struct {
	ID     string  `kit:"arg"    help:"numeric GCD publisher ID"`
	Client *Client `kit:"inject"`
}

// ---- handlers ----

func searchOp(ctx context.Context, in searchInput, emit func(*SeriesRow) error) error {
	if in.Limit <= 0 {
		in.Limit = 10
	}
	if in.Page < 1 {
		in.Page = 1
	}
	offset := (in.Page - 1) * in.Limit

	typ := in.Type
	if typ == "" {
		typ = "series"
	}

	switch typ {
	case "series", "":
		rows, err := in.Client.SearchSeries(ctx, in.Query, in.Limit, offset)
		if err != nil {
			return mapErr(err)
		}
		if len(rows) == 0 {
			return errs.NotFound("no results for %q", in.Query)
		}
		for i := range rows {
			if err := emit(&rows[i]); err != nil {
				return err
			}
		}
	default:
		return errs.Usage("unknown type %q; use series, issue, or publisher", typ)
	}
	return nil
}

func seriesOp(ctx context.Context, in seriesInput, emit func(*SeriesRow) error) error {
	id, err := strconv.Atoi(in.ID)
	if err != nil {
		return errs.Usage("series ID must be a number, got %q", in.ID)
	}
	row, err := in.Client.GetSeries(ctx, id)
	if err != nil {
		return mapErr(err)
	}
	return emit(row)
}

func issuesOp(ctx context.Context, in issuesInput, emit func(*IssueRow) error) error {
	id, err := strconv.Atoi(in.SeriesID)
	if err != nil {
		return errs.Usage("series ID must be a number, got %q", in.SeriesID)
	}
	page := in.Page
	if page < 1 {
		page = 1
	}
	rows, _, err := in.Client.GetIssues(ctx, id, page)
	if err != nil {
		return mapErr(err)
	}
	if len(rows) == 0 {
		return errs.NotFound("no issues found for series %d", id)
	}
	limit := in.Limit
	if limit > 0 && limit < len(rows) {
		rows = rows[:limit]
	}
	for i := range rows {
		if err := emit(&rows[i]); err != nil {
			return err
		}
	}
	return nil
}

func publisherOp(ctx context.Context, in publisherInput, emit func(*PublisherRow) error) error {
	id, err := strconv.Atoi(in.ID)
	if err != nil {
		return errs.Usage("publisher ID must be a number, got %q", in.ID)
	}
	row, err := in.Client.GetPublisher(ctx, id)
	if err != nil {
		return mapErr(err)
	}
	return emit(row)
}

// mapErr converts library errors into kit error kinds.
func mapErr(err error) error {
	switch {
	case err == nil:
		return nil
	case err == ErrNotFound:
		return errs.NotFound("%s", err.Error())
	case err == ErrCloudflare:
		return errs.RateLimited("%s", err.Error())
	default:
		return err
	}
}
