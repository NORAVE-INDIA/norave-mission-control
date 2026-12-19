package leads

import (
	"context"
	"errors"
	"os"
	"strings"
	"testing"
	"time"
)

// fakeRun writes a results file like the real scraper, after checking the arguments.
func fakeRun(t *testing.T, csv string, fail error) func(context.Context, string, []string) error {
	return func(_ context.Context, bin string, args []string) error {
		if bin != "/fake/scraper" {
			t.Errorf("bin = %s", bin)
		}
		got := map[string]string{}
		for i := 0; i+1 < len(args); i += 2 {
			got[args[i]] = args[i+1]
		}
		q, err := os.ReadFile(got["-input"])
		if err != nil || !strings.Contains(string(q), "leather belt makers") || got["-depth"] != "2" {
			t.Errorf("args %v, queries %q", args, q)
		}
		if fail != nil {
			return fail
		}
		return os.WriteFile(got["-results"], []byte(csv), 0o600)
	}
}

func waitDone(t *testing.T, s *Scraper) ScrapeJob {
	t.Helper()
	for range 200 {
		if j := s.Job(); !j.Running {
			return j
		}
		time.Sleep(10 * time.Millisecond)
	}
	t.Fatal("the search never finished")
	return ScrapeJob{}
}

func TestScraperRun(t *testing.T) {
	csv := "input_id,link,title,category,address,phone,review_count,review_rating,place_id\n" +
		"1,https://maps.google.com/?cid=1,Kapoor Hides,Leather supplier,\"5 Lane, Sometown, Somestate 100001, Somecountry\",098765 11111,12,4.5,P1\n"
	// The search holds until the second start has been tried, so it is still going then however fast the machine is.
	release := make(chan struct{})
	run := fakeRun(t, csv, nil)
	s := &Scraper{Bin: "/fake/scraper", run: func(ctx context.Context, bin string, args []string) error {
		<-release
		return run(ctx, bin, args)
	}}
	marked := false
	j, err := s.Start([]string{"  leather belt makers   in a city ", ""}, 0, "Owner", func(_ context.Context, p []Place) []Place {
		marked = true
		return p
	})
	if err != nil || !j.Running || len(j.Queries) != 1 || j.Queries[0] != "leather belt makers in a city" {
		t.Fatalf("start: %v %+v", err, j)
	}
	if _, err := s.Start([]string{"another search"}, 2, "Owner", nil); err == nil {
		t.Error("a second run while one is going must be refused")
	}
	close(release)
	done := waitDone(t, s)
	if done.Error != "" || len(done.Places) != 1 || done.Places[0].PlaceID != "P1" || !marked {
		t.Fatalf("done: %+v marked=%v", done, marked)
	}
}

func TestScraperRefusals(t *testing.T) {
	missing := &Scraper{}
	if _, err := missing.Start([]string{"leather"}, 2, "", nil); err == nil || !strings.Contains(err.Error(), "SCRAPER_MISSING") {
		t.Errorf("not installed: %v", err)
	}
	s := &Scraper{Bin: "/fake/scraper"}
	for _, qs := range [][]string{{}, {"ab"}, {"a", "b c", "d e", "f g", "h i", "j k"}, {strings.Repeat("x", 121)}} {
		if _, err := s.Start(qs, 2, "", nil); err == nil {
			t.Errorf("%q must be refused", qs)
		}
	}
	failing := &Scraper{Bin: "/fake/scraper", run: fakeRun(t, "", errors.New("exit 1"))}
	if _, err := failing.Start([]string{"leather belt makers"}, 2, "", nil); err != nil {
		t.Fatal(err)
	}
	if j := waitDone(t, failing); !strings.Contains(j.Error, "stopped with an error") {
		t.Errorf("failure: %+v", j)
	}
}
