package ci

import (
	"errors"
	"os"
	"regexp"
	"strings"
	"testing"
)

// The image is distroless static, which has no dynamic loader. The WebP library
// links dynamically (through purego) unless built with the nodynamic tag, and
// then the API fails to start on Cloud Run with "failed to load /app/api". Every
// go build in the Dockerfile must carry the tag and CGO_ENABLED=0.
func TestDockerfileBuildsStaticBinaries(t *testing.T) {
	raw, err := os.ReadFile("../../Dockerfile")
	if errors.Is(err, os.ErrNotExist) {
		t.Skip("the Dockerfile is not next to this checkout")
	}
	if err != nil {
		t.Fatal(err)
	}
	builds := regexp.MustCompile(`[^\n]*go build [^\n]*`).FindAllString(string(raw), -1)
	if len(builds) < 3 {
		t.Fatalf("want the api, migrate and worker builds, found %d", len(builds))
	}
	for _, b := range builds {
		if !strings.Contains(b, "CGO_ENABLED=0") || !strings.Contains(b, "-tags nodynamic") {
			t.Errorf("this build would not be a static binary:\n%s", strings.TrimSpace(b))
		}
	}
	if !strings.Contains(string(raw), "distroless/static") {
		t.Error("the runtime image changed; recheck whether binaries must be static")
	}
}
