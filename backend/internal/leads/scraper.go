package leads

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"github.com/NORAVE-INDIA/norave-mission-control/backend/internal/httpapi"
)

// The Google Maps scraper (github.com/gosom/google-maps-scraper) runs on the computer Mission Control runs
// on, one search at a time. It is found at GMAPS_SCRAPER_BIN, on the PATH, or in ~/go/bin. Where it is not
// installed (the cloud), the screen says so and Find places or a CSV import is the way in.

const (
	// MaxScrapeQueries is the most searches one run takes.
	MaxScrapeQueries = 5
	// scrapeTimeout stops a run that hangs.
	scrapeTimeout = 15 * time.Minute
	scraperName   = "google-maps-scraper"
)

// ScrapeJob is the one run in progress or the last one finished.
type ScrapeJob struct {
	Running    bool       `json:"running"`
	Queries    []string   `json:"queries"`
	Depth      int        `json:"depth"`
	StartedAt  *time.Time `json:"started_at"`
	FinishedAt *time.Time `json:"finished_at"`
	Places     []Place    `json:"places"`
	Error      string     `json:"error"`
	By         string     `json:"by"`
}

// Scraper runs the program and keeps the last job in memory.
type Scraper struct {
	mu     sync.Mutex
	job    ScrapeJob
	cancel context.CancelFunc
	// Bin is the program path, "" when it is not installed.
	Bin string
	// run executes the program; tests replace it.
	run func(ctx context.Context, bin string, args []string) error
}

// NewScraper finds the program.
func NewScraper() *Scraper {
	return &Scraper{Bin: findScraper(), run: runCommand, job: ScrapeJob{Queries: []string{}, Places: []Place{}}}
}

func findScraper() string {
	if p := strings.TrimSpace(os.Getenv("GMAPS_SCRAPER_BIN")); p != "" {
		if st, err := os.Stat(p); err == nil && !st.IsDir() { //nolint:gosec // set by whoever runs the server, not by a request
			return p
		}
		return ""
	}
	if p, err := exec.LookPath(scraperName); err == nil {
		return p
	}
	if home, err := os.UserHomeDir(); err == nil {
		p := filepath.Join(home, "go", "bin", scraperName)
		if st, err := os.Stat(p); err == nil && !st.IsDir() {
			return p
		}
	}
	return ""
}

func runCommand(ctx context.Context, bin string, args []string) error {
	cmd := exec.CommandContext(ctx, bin, args...) //nolint:gosec // fixed program, arguments built here, no shell
	cmd.Stdout, cmd.Stderr = nil, nil
	return cmd.Run()
}

// Available reports whether the program is installed here.
func (s *Scraper) Available() bool { return s != nil && s.Bin != "" }

// Job returns a copy of the current job.
func (s *Scraper) Job() ScrapeJob {
	s.mu.Lock()
	defer s.mu.Unlock()
	j := s.job
	j.Queries = append([]string{}, j.Queries...)
	j.Places = append([]Place{}, j.Places...)
	return j
}

// cleanQueries keeps 1 to 5 one line searches of 3 to 120 characters.
func cleanQueries(in []string) ([]string, error) {
	out := []string{}
	for _, q := range in {
		q = strings.Join(strings.Fields(q), " ")
		if q == "" {
			continue
		}
		if len(q) < 3 || len(q) > 120 {
			return nil, fieldErr("queries", "Each search is 3 to 120 characters, for example leather belt makers in a city.")
		}
		out = append(out, q)
	}
	if len(out) == 0 {
		return nil, fieldErr("queries", "Type at least one search.")
	}
	if len(out) > MaxScrapeQueries {
		return nil, fieldErr("queries", fmt.Sprintf("At most %d searches a run.", MaxScrapeQueries))
	}
	return out, nil
}

func fieldErr(field, msg string) *httpapi.Problem {
	return &httpapi.Problem{Status: http.StatusBadRequest, Code: "VALIDATION", Message: msg, Fields: map[string]string{field: msg}}
}

// Start begins a run in the background. done is called with the places when it ends (to mark the saved ones).
func (s *Scraper) Start(queries []string, depth int, by string, done func(context.Context, []Place) []Place) (ScrapeJob, error) {
	if !s.Available() {
		return ScrapeJob{}, &httpapi.Problem{Status: http.StatusConflict, Code: "SCRAPER_MISSING",
			Message: "The Google Maps search runs only on the Mac with the scraper installed. Use Find places or Import CSV here."}
	}
	qs, err := cleanQueries(queries)
	if err != nil {
		return ScrapeJob{}, err
	}
	if depth < 1 || depth > 5 {
		depth = 2
	}
	s.mu.Lock()
	if s.job.Running {
		s.mu.Unlock()
		return ScrapeJob{}, &httpapi.Problem{Status: http.StatusConflict, Code: "SCRAPE_RUNNING", Message: "A search is already running. Wait for it or stop it."}
	}
	now := time.Now().UTC()
	ctx, cancel := context.WithTimeout(context.Background(), scrapeTimeout)
	s.cancel = cancel
	s.job = ScrapeJob{Running: true, Queries: qs, Depth: depth, StartedAt: &now, Places: []Place{}, By: by}
	s.mu.Unlock()

	// The answer is the job as it starts: read after the search began, a quick search could already be finished.
	started := s.Job()
	go s.work(ctx, cancel, qs, depth, done)
	return started, nil
}

func (s *Scraper) work(ctx context.Context, cancel context.CancelFunc, qs []string, depth int, done func(context.Context, []Place) []Place) {
	defer cancel()
	places, err := s.scrape(ctx, qs, depth)
	if err == nil && done != nil {
		places = done(ctx, places)
	}
	finished := time.Now().UTC()
	s.mu.Lock()
	defer s.mu.Unlock()
	s.job.Running, s.job.FinishedAt = false, &finished
	switch {
	case errors.Is(ctx.Err(), context.Canceled):
		s.job.Error = "The search was stopped."
	case errors.Is(ctx.Err(), context.DeadlineExceeded):
		s.job.Error = "The search took too long and was stopped. Try fewer searches."
	case err != nil:
		s.job.Error = err.Error()
	default:
		s.job.Places = places
	}
	slog.Info(fmt.Sprintf("Google Maps search finished: %d places for %d searches", len(s.job.Places), len(qs)), "error", s.job.Error)
}

// scrapeErr is a failure whose text is a sentence for the screen.
type scrapeErr string

func (e scrapeErr) Error() string { return string(e) }

func (s *Scraper) scrape(ctx context.Context, qs []string, depth int) ([]Place, error) {
	dir, err := os.MkdirTemp("", "norave-gmaps-")
	if err != nil {
		return nil, scrapeErr("A work folder could not be made.")
	}
	defer func() { _ = os.RemoveAll(dir) }()
	in, out := filepath.Join(dir, "queries.txt"), filepath.Join(dir, "results.csv")
	if err := os.WriteFile(in, []byte(strings.Join(qs, "\n")+"\n"), 0o600); err != nil {
		return nil, scrapeErr("The searches could not be written.")
	}
	args := []string{"-input", in, "-results", out, "-depth", fmt.Sprint(depth), "-c", "2", "-exit-on-inactivity", "2m", "-lang", "en"}
	if err := s.run(ctx, s.Bin, args); err != nil && ctx.Err() == nil {
		slog.Warn("Google Maps scraper failed", "error", err)
		return nil, scrapeErr("The scraper stopped with an error. Try again, or fewer searches.")
	}
	f, err := os.Open(out) //nolint:gosec // our own temp file
	if err != nil {
		return []Place{}, nil
	}
	defer func() { _ = f.Close() }()
	places, err := ParseCSV(f)
	var bad ErrCSV
	if errors.As(err, &bad) {
		return []Place{}, nil // no rows found is an empty result, not an error
	}
	return places, err
}

// Stop ends the running search.
func (s *Scraper) Stop() {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.job.Running && s.cancel != nil {
		s.cancel()
	}
}
