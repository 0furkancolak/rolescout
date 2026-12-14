package techcareer

import (
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"strings"
	"testing"
	"time"

	"example.com/rolescout/api/internal/crawl"
	"example.com/rolescout/api/internal/ingest"
)

type rewrite struct{ target *url.URL }

func (r rewrite) RoundTrip(req *http.Request) (*http.Response, error) {
	out := req.Clone(req.Context())
	out.Host = req.URL.Host
	out.URL.Scheme, out.URL.Host = r.target.Scheme, r.target.Host
	return http.DefaultTransport.RoundTrip(out)
}

func adapter(t *testing.T, h http.HandlerFunc) *Adapter {
	t.Helper()
	srv := httptest.NewServer(h)
	t.Cleanup(srv.Close)
	target, _ := url.Parse(srv.URL)
	return New(crawl.New(crawl.Options{AllowPrivate: true, UserAgent: "RoleScout/test", HostInterval: time.Millisecond, Transport: rewrite{target}}))
}

func fixture(t *testing.T) []byte {
	t.Helper()
	b, err := os.ReadFile("testdata/list.html")
	if err != nil {
		t.Fatal(err)
	}
	return b
}

func TestParsePageReadsJobs(t *testing.T) {
	jobs, pages, err := parsePage(fixture(t))
	if err != nil || pages != 2 || len(jobs) != 4 {
		t.Fatalf("jobs %d pages %d err %v", len(jobs), pages, err)
	}
	j := jobs[0]
	if j.ExternalID != "10493" || j.Title != "Kıdemli Dijital Pazarlama Uzmanı" ||
		j.URL != "https://www.techcareer.net/jobs/detail/kdemli-dijital-pazarlama-uzman-4614332" ||
		!strings.HasPrefix(j.Company, "ZAREN GRUP") || j.Location != "İstanbul(Avr.) / Türkiye" ||
		j.CountryCode != "TR" || j.Arrangement != "onsite" {
		t.Errorf("first job = %+v", j)
	}
	if jobs[2].Arrangement != "hybrid" {
		t.Errorf("hybrid job = %+v", jobs[2])
	}
	if h := jobs[3]; h.Company != "Lojistik sektöründe bir firma" || h.Arrangement != "remote" {
		t.Errorf("hidden-company job = %+v", h)
	}
}

func TestFetchReadsEveryPage(t *testing.T) {
	body := fixture(t)
	var asked []string
	a := adapter(t, func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/robots.txt" {
			http.NotFound(w, r)
			return
		}
		asked = append(asked, r.URL.RawQuery)
		w.Header().Set("Content-Type", "text/html")
		w.Write(body) // the same jobs on both pages: duplicates are dropped
	})
	jobs, err := a.Fetch(t.Context(), map[string]any{})
	if err != nil || len(jobs) != 4 {
		t.Fatalf("jobs %d err %v", len(jobs), err)
	}
	if len(asked) != 2 || asked[0] != "" || asked[1] != "jobs%5Bpage%5D=2" {
		t.Errorf("pages asked: %q", asked)
	}
}

func TestFetchPageLimitAndBlocked(t *testing.T) {
	body := fixture(t)
	a := adapter(t, func(w http.ResponseWriter, r *http.Request) {
		switch {
		case r.URL.Path == "/robots.txt":
			http.NotFound(w, r)
		case r.URL.RawQuery != "":
			http.Error(w, "denied", http.StatusForbidden)
		default:
			w.Write(body)
		}
	})
	if jobs, err := a.Fetch(t.Context(), map[string]any{"max_pages": "1"}); len(jobs) != 4 || !ingest.IsIncompleteSnapshot(err) {
		t.Errorf("page limit: jobs %d err %v", len(jobs), err)
	}
	if jobs, err := a.Fetch(t.Context(), map[string]any{}); len(jobs) != 4 || !ingest.IsIncompleteSnapshot(err) {
		t.Errorf("403 on page 2 must keep page 1 as incomplete: jobs %d err %v", len(jobs), err)
	}
	blocked := adapter(t, func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/robots.txt" {
			http.NotFound(w, r)
			return
		}
		http.Error(w, "denied", http.StatusForbidden)
	})
	if _, err := blocked.Fetch(t.Context(), map[string]any{}); !ingest.IsRetryable(err) {
		t.Errorf("403 on page 1 must be retryable: %v", err)
	}
}

func TestEmptyListIsIncomplete(t *testing.T) {
	a := adapter(t, func(w http.ResponseWriter, r *http.Request) { w.Write([]byte("<html>redesigned</html>")) })
	if _, err := a.Fetch(t.Context(), map[string]any{}); !ingest.IsIncompleteSnapshot(err) {
		t.Errorf("a page without data must not close jobs: %v", err)
	}
	if err := New(nil).Validate(map[string]any{"max_pages": "x"}); err == nil {
		t.Error("bad max_pages accepted")
	}
}
