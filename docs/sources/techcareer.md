# Source Review - techcareer.net job list (`techcareer`)

Reviewed: 2026-12-14
Adapter: `techcareer` (`api/internal/ingest/techcareer`)

## Access method
techcareer.net is a Turkish site for IT jobs. Its job list
(`https://www.techcareer.net/jobs`, then `?jobs[page]=2` and so on, 20 jobs a
page) is rendered on the server by Next.js, and the page carries its jobs as
JSON in the `__NEXT_DATA__` script that every visitor receives. The adapter reads
that list only: id, title, employer (or the employer description when the
company is hidden), city and work model. Posting pages are not read, so there
are no descriptions; matching works from the title, employer, city and model.
Each job links to its posting (`/jobs/detail/<slug>`).

One source, created by a migration. The list had 114 jobs on six pages when
the adapter was written; `max_pages` (default 15) caps a sync.

## Terms and limits
- `robots.txt` of techcareer.net disallows only click-tracking paths
  (`*/clkn/*`, `*/clkg/*`, `*?lpt=*`); `/jobs` is allowed. The crawler checks it
  for every request. No sign-in, no API, no application pages.
- The site's terms may restrict automated reading; robots.txt is the published
  signal of what automated clients may fetch, and this adapter stays within it.
  An administrator who cannot accept that can disable the adapter
  (`admin adapters disable -adapter techcareer`).
- Requests go through the polite crawler (its per-host interval applies), one
  list of a few pages every 12 hours.
- A 403 or 429 on the first page is retried later. On a later page, the jobs
  read so far are stored and the snapshot is marked incomplete, so nothing is
  closed. A page without list data is incomplete too. Jobs close only when the
  whole list was read.

## Verification
Unit tests read a trimmed real list page (three jobs plus one with a hidden
company), the work models, paging, the page limit, a 403 on the first and on a
later page, a page without data, and config validation. A live sync on
2026-12-14 read the whole list.
