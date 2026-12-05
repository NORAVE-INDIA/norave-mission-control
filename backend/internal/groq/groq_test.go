package groq

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestModelsKeepsActiveOnesWithDetails(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Authorization") != "Bearer k" {
			w.WriteHeader(http.StatusUnauthorized)
			return
		}
		_, _ = w.Write([]byte(`{"data":[
			{"id":"qwen/qwen3.8-27b","owned_by":"Alibaba Cloud","active":true,"context_window":131072,"created":1764892800},
			{"id":"old/gone","owned_by":"Meta","active":false,"context_window":8192,"created":1},
			{"id":"openai/gpt-oss-120b","owned_by":"OpenAI","active":true,"context_window":131072,"created":1754438400},
			{"id":"no-active-field","owned_by":"Groq","context_window":4096}]}`))
	}))
	defer srv.Close()
	list, err := Models(context.Background(), nil, srv.URL, "k")
	if err != nil {
		t.Fatal(err)
	}
	ids := []string{}
	for _, m := range list {
		ids = append(ids, m.ID)
	}
	want := []string{"qwen/qwen3.8-27b", "no-active-field", "openai/gpt-oss-120b"} // by maker: Alibaba, Groq, OpenAI
	if len(ids) != len(want) {
		t.Fatalf("ids %v, want %v", ids, want)
	}
	for i := range want {
		if ids[i] != want[i] {
			t.Fatalf("ids %v, want %v", ids, want)
		}
	}
	if list[0].Maker != "Alibaba Cloud" || list[0].Context != 131072 || list[0].Added.Year() != 2025 {
		t.Fatalf("details %+v", list[0])
	}
	if !list[1].Added.IsZero() {
		t.Fatalf("a model without a date gets one: %v", list[1].Added)
	}
	if _, err := Models(context.Background(), nil, srv.URL, "wrong"); !errors.Is(err, ErrRefusedKey) {
		t.Fatalf("a refused key: %v", err)
	}
}

func TestGone(t *testing.T) {
	cases := []struct {
		status int
		body   string
		want   bool
	}{
		{404, `{"error":{"code":"model_not_found"}}`, true},
		{404, ``, true},
		{400, `{"error":{"message":"The model x has been decommissioned","code":"model_decommissioned"}}`, true},
		{400, `{"error":{"code":"model_not_found"}}`, true},
		{400, `{"error":{"message":"image input is not supported","code":"invalid_request_error"}}`, false},
		{429, `model_not_found`, false},
		{200, ``, false},
	}
	for _, c := range cases {
		if got := Gone(c.status, []byte(c.body)); got != c.want {
			t.Errorf("Gone(%d, %s) = %v, want %v", c.status, c.body, got, c.want)
		}
	}
}

func TestReason(t *testing.T) {
	if got := Reason([]byte(`{"error":{"message":"  This model does not support images. "}}`)); got != "This model does not support images." {
		t.Fatalf("got %q", got)
	}
	if got := Reason([]byte(`{"error":{"message":"Limit reached for organization org_01abc on model x"}}`)); strings.Contains(got, "org_01abc") {
		t.Fatalf("an account id is shown: %q", got)
	}
	if got := Reason([]byte(`not json`)); got != "" {
		t.Fatalf("got %q", got)
	}
}
