package catalog

import (
	"encoding/json"
	"fmt"
	"strings"
)

// Product details and questions (Phase 2, step 2-2): the facts a shopper and an AI answer both need, as label and
// value lines (Material: Full grain leather), and the questions people ask with their answers. Plain text, edited
// with the product and published with it. The store shows them on the product page and in its structured data.

// Limits of the details and questions. To change one, change its line (the database checks the list lengths).
const (
	maxDetails      = 12
	maxDetailLabel  = 40
	maxDetailValue  = 160
	maxQuestions    = 8
	maxQuestionText = 160
	maxAnswerText   = 800
)

// Detail is one fact line of a product.
type Detail struct {
	Label string `json:"label"`
	Value string `json:"value"`
}

// Question is one question shoppers ask, with its answer.
type Question struct {
	Question string `json:"question"`
	Answer   string `json:"answer"`
}

// checkDetails cleans the lines a person typed and returns the problem per field (details.2.value).
func checkDetails(in []Detail, bad map[string]string) []Detail {
	if len(in) > maxDetails {
		bad["details"] = fmt.Sprintf("Keep to %d details.", maxDetails)
		return nil
	}
	out := make([]Detail, 0, len(in))
	seen := map[string]bool{}
	for i, d := range in {
		f := fmt.Sprintf("details.%d", i)
		label := storyLine(d.Label, maxDetailLabel, false, f+".label", bad)
		value := storyLine(d.Value, maxDetailValue, false, f+".value", bad)
		switch {
		case label == "" && value == "":
			continue // an empty row is dropped, not refused
		case label == "":
			bad[f+".label"] = "Name the detail, like Material."
			continue
		case value == "":
			bad[f+".value"] = "Fill in the detail, or remove the line."
			continue
		case seen[strings.ToLower(label)]:
			bad[f+".label"] = label + " is in the list twice."
			continue
		}
		seen[strings.ToLower(label)] = true
		out = append(out, Detail{Label: label, Value: value})
	}
	return out
}

// CheckQuestions cleans the questions a person typed and returns the problem per field (questions.1.answer), the field
// names starting with field. The contact page's questions keep the same rules.
func CheckQuestions(in []Question, field string, bad map[string]string) []Question {
	if len(in) > maxQuestions {
		bad[field] = fmt.Sprintf("Keep to %d questions.", maxQuestions)
		return nil
	}
	out := make([]Question, 0, len(in))
	for i, q := range in {
		f := fmt.Sprintf("%s.%d", field, i)
		question := storyLine(q.Question, maxQuestionText, false, f+".question", bad)
		answer := storyLine(q.Answer, maxAnswerText, true, f+".answer", bad)
		switch {
		case question == "" && answer == "":
			continue
		case question == "":
			bad[f+".question"] = "Write the question."
			continue
		case answer == "":
			bad[f+".answer"] = "Write the answer, or remove the question."
			continue
		}
		out = append(out, Question{Question: question, Answer: answer})
	}
	return out
}

func storyLine(raw string, max int, multiline bool, field string, bad map[string]string) string {
	v, ok := CleanText(raw, multiline)
	switch {
	case !ok:
		bad[field] = "Remove the special characters."
	case tooLong(v, max):
		bad[field] = "Keep this to " + itoa(max) + " characters or fewer."
	}
	return v
}

// detailsText is the details in plain words, for the history (one line each).
func detailsText(list []Detail) string {
	lines := make([]string, 0, len(list))
	for _, d := range list {
		lines = append(lines, d.Label+": "+d.Value)
	}
	return strings.Join(lines, "\n")
}

// QuestionsText is the questions in plain words, for the history (one line each).
func QuestionsText(list []Question) string {
	lines := make([]string, 0, len(list))
	for _, q := range list {
		lines = append(lines, q.Question+" "+q.Answer)
	}
	return strings.Join(lines, "\n")
}

// detailsOf and questionsOf read the stored lists. A broken value reads as empty rather than failing a page.
func detailsOf(raw []byte) []Detail {
	out := []Detail{}
	_ = json.Unmarshal(raw, &out)
	return out
}

func questionsOf(raw []byte) []Question {
	out := []Question{}
	_ = json.Unmarshal(raw, &out)
	return out
}

// storyJSON writes a list for the database, always as an array.
func storyJSON[T any](list []T) []byte {
	if list == nil {
		list = []T{}
	}
	b, _ := json.Marshal(list)
	return b
}
