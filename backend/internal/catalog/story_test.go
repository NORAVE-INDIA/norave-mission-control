package catalog

import (
	"strings"
	"testing"
)

func TestCheckDetails(t *testing.T) {
	tests := []struct {
		name string
		in   []Detail
		want []Detail
		bad  map[string]string
	}{
		{"cleaned and empty rows dropped", []Detail{{" Material ", " Full grain leather "}, {"", ""}}, []Detail{{"Material", "Full grain leather"}}, nil},
		{"a label without a value", []Detail{{"Lining", ""}}, nil, map[string]string{"details.0.value": "Fill in the detail"}},
		{"a value without a label", []Detail{{"", "Leather"}}, nil, map[string]string{"details.0.label": "Name the detail"}},
		{"the same label twice", []Detail{{"Sole", "Leather"}, {"sole", "Rubber"}}, nil, map[string]string{"details.1.label": "twice"}},
		{"too long", []Detail{{"Care", strings.Repeat("a", maxDetailValue+1)}}, nil, map[string]string{"details.0.value": "160 characters"}},
		{"too many", make([]Detail, maxDetails+1), nil, map[string]string{"details": "Keep to 12"}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			bad := map[string]string{}
			got := checkDetails(tt.in, bad)
			for f, says := range tt.bad {
				if !strings.Contains(bad[f], says) {
					t.Errorf("%s = %q, want %q (all %v)", f, bad[f], says, bad)
				}
			}
			if tt.bad == nil {
				if len(bad) > 0 {
					t.Fatalf("refused: %v", bad)
				}
				if len(got) != len(tt.want) || (len(got) > 0 && got[0] != tt.want[0]) {
					t.Errorf("got %v, want %v", got, tt.want)
				}
			}
		})
	}
}

func TestCheckQuestions(t *testing.T) {
	bad := map[string]string{}
	got := CheckQuestions([]Question{{" Does it run small? ", "Order your usual size.\nIt softens with wear."}, {"", ""}}, "questions", bad)
	if len(bad) > 0 || len(got) != 1 || got[0].Question != "Does it run small?" || !strings.Contains(got[0].Answer, "\n") {
		t.Fatalf("got %v, bad %v", got, bad)
	}
	bad = map[string]string{}
	CheckQuestions([]Question{{"Is it waterproof?", ""}}, "questions", bad)
	if !strings.Contains(bad["questions.0.answer"], "Write the answer") {
		t.Errorf("bad = %v", bad)
	}
	bad = map[string]string{}
	CheckQuestions(make([]Question, maxQuestions+1), "questions", bad)
	if !strings.Contains(bad["questions"], "Keep to 8") {
		t.Errorf("bad = %v", bad)
	}
}

func TestStoryRoundTrip(t *testing.T) {
	d := []Detail{{"Material", "Felt"}}
	if got := detailsOf(storyJSON(d)); len(got) != 1 || got[0] != d[0] {
		t.Errorf("details round trip = %v", got)
	}
	if string(storyJSON[Question](nil)) != "[]" {
		t.Error("an empty list must be stored as []")
	}
	if got := detailsOf([]byte("not json")); len(got) != 0 {
		t.Error("a broken value reads as empty")
	}
	if detailsText(d) != "Material: Felt" {
		t.Errorf("history text = %q", detailsText(d))
	}
}
