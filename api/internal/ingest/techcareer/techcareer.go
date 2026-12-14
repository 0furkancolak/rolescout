// Package techcareer reads the public job list of techcareer.net, a Turkish
// site for IT jobs. The list pages are server-rendered by Next.js and carry
// their jobs as JSON in the __NEXT_DATA__ script that every visitor gets; the
// adapter reads that list only, not the posting pages. See
// docs/sources/techcareer.md.
package techcareer

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"regexp"
	"strconv"
	"strings"
	"time"

	"example.com/rolescout/api/internal/crawl"
	"example.com/rolescout/api/internal/ingest"
)

const (
	listURL = "https://www.techcareer.net/jobs"
	// DefaultMaxPages bounds the pages read (20 jobs each); the whole list was
	// six pages when the adapter was written.
	DefaultMaxPages = 15
)

// Adapter reads the whole list. Config: {} or {"max_pages": "15"}.
type Adapter struct{ Client *crawl.Client }

func New(c *crawl.Client) *Adapter { return &Adapter{Client: c} }

var digits = regexp.MustCompile(`^[0-9]{1,3}$`)

func (a *Adapter) Validate(config map[string]any) error {
	return ingest.CheckConfig(config, ingest.Field{Name: "max_pages", Pattern: digits, Optional: true})
}

func (a *Adapter) FetchTimeout(map[string]any) time.Duration { return 15 * time.Minute }

func maxPages(config map[string]any) int {
	if n, err := strconv.Atoi(ingest.ConfigString(config, "max_pages")); err == nil && n > 0 {
		return n
	}
	return DefaultMaxPages
}

func (a *Adapter) Fetch(ctx context.Context, config map[string]any) ([]ingest.RawListing, error) {
	if err := a.Validate(config); err != nil {
		return nil, err
	}
	limit := maxPages(config)
	var out []ingest.RawListing
	seen := map[string]bool{}
	for page, last := 1, 1; page <= last; page++ {
		if page > limit {
			return out, ingest.Incomplete("page limit of %d reached", limit)
		}
		u := listURL
		if page > 1 {
			u += "?jobs%5Bpage%5D=" + strconv.Itoa(page)
		}
		res, err := a.Client.Get(ctx, u, "text/html,application/xhtml+xml", nil)
		if err != nil {
			if page == 1 {
				return nil, classify(err)
			}
			return out, ingest.Incomplete("page %d of the list could not be read: %v", page, err)
		}
		jobs, pageCount, err := parsePage(res.Body)
		if err != nil {
			if page == 1 {
				return nil, ingest.Incomplete("%v", err)
			}
			return out, ingest.Incomplete("page %d: %v", page, err)
		}
		last = pageCount
		for _, j := range jobs {
			if !seen[j.ExternalID] {
				seen[j.ExternalID] = true
				out = append(out, j)
			}
		}
	}
	if len(out) == 0 {
		// The list is never really empty; a layout change must not close every job.
		return nil, ingest.Incomplete("no jobs found on the list")
	}
	return out, nil
}

func classify(err error) error {
	var se *crawl.StatusError
	if errors.As(err, &se) {
		switch se.StatusCode {
		case 404, 410:
			return fmt.Errorf("%w: %w", ingest.ErrBoardNotFound, err)
		case 403, 429:
			return ingest.Retryable(fmt.Errorf("techcareer.net is limiting requests: %w", err))
		}
	}
	if crawl.IsTemporary(err) {
		return ingest.Retryable(err)
	}
	return err
}

var nextData = regexp.MustCompile(`(?s)<script id="__NEXT_DATA__"[^>]*>(.*?)</script>`)

type item struct {
	ID                int      `json:"id"`
	Title             string   `json:"title"`
	Slug              string   `json:"slug"`
	WorkPlaces        []string `json:"workPlaces"`
	Location          string   `json:"location"`
	IsCompanyHidden   *bool    `json:"isCompanyHidden"`
	HiddenCompanyInfo string   `json:"hiddenCompanyInfo"`
	Owner             struct {
		Name string `json:"name"`
	} `json:"owner"`
}

// Keys are the site's own spelling: strings.ToLower turns "İ" into "i̇", not "i".
var arrangements = map[string]string{"İş Yerinde": "onsite", "Hibrit": "hybrid", "Uzaktan": "remote"}

// parsePage returns the jobs of one list page and the number of pages.
func parsePage(body []byte) ([]ingest.RawListing, int, error) {
	m := nextData.FindSubmatch(body)
	if m == nil {
		return nil, 0, errors.New("no __NEXT_DATA__ on the list page")
	}
	var doc struct {
		Props struct {
			PageProps struct {
				InitialJobList struct {
					Pagination struct {
						PageCount int `json:"pageCount"`
					} `json:"pagination"`
					JobListItems []item `json:"jobListItems"`
				} `json:"initialJobList"`
			} `json:"pageProps"`
		} `json:"props"`
	}
	if err := json.Unmarshal(m[1], &doc); err != nil {
		return nil, 0, fmt.Errorf("list data: %w", err)
	}
	list := doc.Props.PageProps.InitialJobList
	var out []ingest.RawListing
	for _, it := range list.JobListItems {
		company := strings.TrimSpace(it.Owner.Name)
		if it.IsCompanyHidden != nil && *it.IsCompanyHidden || company == "" {
			company = strings.TrimSpace(it.HiddenCompanyInfo)
		}
		title := strings.TrimSpace(it.Title)
		if it.ID == 0 || it.Slug == "" || title == "" || company == "" {
			continue
		}
		raw := ingest.RawListing{
			ExternalID: strconv.Itoa(it.ID),
			URL:        listURL + "/detail/" + it.Slug,
			Title:      title,
			Company:    company,
			Location:   it.Location,
		}
		if len(it.WorkPlaces) == 1 {
			raw.Arrangement = arrangements[strings.TrimSpace(it.WorkPlaces[0])]
		}
		if strings.HasSuffix(it.Location, "/ Türkiye") {
			raw.CountryCode = "TR"
		}
		out = append(out, raw)
	}
	return out, list.Pagination.PageCount, nil
}
