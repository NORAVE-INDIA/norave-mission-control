package site

import (
	"strings"
	"testing"
)

func TestCheckMode(t *testing.T) {
	tests := []struct {
		name string
		in   Mode
		bad  map[string]string // field -> part of the message
	}{
		{"open with nothing written", Mode{State: modeOpen}, nil},
		{"a save without a state", Mode{Title: "Back at 5 PM"}, map[string]string{"mode.state": "Choose open"}},
		{"open keeps old words", Mode{State: modeOpen, Title: "We open soon"}, nil},
		{"opening soon", Mode{State: modeComingSoon, Title: "**Opening** soon", Body: "Hats, belts and boots.\n\nWrite to us."}, nil},
		{"closed without a headline", Mode{State: modeMaintenance}, map[string]string{"mode.title": "Write the headline"}},
		{"unknown mode", Mode{State: "hidden", Title: "x"}, map[string]string{"mode.state": "Choose open"}},
		{"headline too long", Mode{State: modeComingSoon, Title: strings.Repeat("a", maxModeTitle+1)}, map[string]string{"mode.title": "80 characters"}},
		{"message too long", Mode{State: modeComingSoon, Title: "Soon", Body: strings.Repeat("a", maxModeBody+1)}, map[string]string{"mode.body": "300 characters"}},
		{"special characters", Mode{State: modeComingSoon, Title: "Soo\u0007n"}, map[string]string{"mode.title": "special characters"}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			out, bad := checkMode(tt.in)
			for f, says := range tt.bad {
				if !strings.Contains(bad[f], says) {
					t.Errorf("%s = %q, want it to say %q (all: %v)", f, bad[f], says, bad)
				}
			}
			if tt.bad == nil && len(bad) > 0 {
				t.Errorf("unexpected refusals %v", bad)
			}
			if tt.bad == nil && out["state"] != tt.in.State {
				t.Errorf("state = %v, want %v", out["state"], tt.in.State)
			}
		})
	}
}

func TestModeOfFlatAndReadiness(t *testing.T) {
	if m := modeOf(map[string]any{}); m.State != modeOpen {
		t.Errorf("a site without a mode is open, got %q", m.State)
	}
	m := modeOf(map[string]any{"mode": map[string]any{"state": "maintenance", "title": "Back soon", "body": ""}})
	out := map[string]any{}
	modeFlat(m, out)
	if out["mode_state"] != "Back shortly" || out["mode_title"] != "Back soon" {
		t.Errorf("flat = %v", out)
	}
	if r := modeReadiness(m); len(r) != 1 || r[0].Level != levelWarning {
		t.Errorf("a closed store warns, got %v", r)
	}
	if r := modeReadiness(Mode{State: modeOpen}); len(r) != 0 {
		t.Errorf("an open store does not warn, got %v", r)
	}
}

func TestRestoreKeepsTodaysMode(t *testing.T) {
	base := map[string]any{"mode": map[string]any{"state": modeOpen, "title": "", "body": ""}}
	old := map[string]any{"mode": map[string]any{"state": modeComingSoon, "title": "Soon", "body": ""}}
	if got := modeOf(restoredPayload(base, nil, old)); got.State != modeOpen {
		t.Errorf("restoring an old version changed whether the store is open: %q", got.State)
	}
}
