package csvsafe

import "testing"

func TestCell(t *testing.T) {
	for in, want := range map[string]string{"a@b.c": "a@b.c", "=SUM(1)": "'=SUM(1)", "-1": "'-1", "@x": "'@x", "+1+1": "'+1+1", " =1": "'" + " =1", "\n=1": "'\n=1", "  ": "  ", "": "", "ok - fine": "ok - fine",
		`=HYPERLINK("https://evil.example","Open")`: `'=HYPERLINK("https://evil.example","Open")`} {
		if got := Cell(in); got != want {
			t.Errorf("%q: %q", in, got)
		}
	}
}

func TestRow(t *testing.T) {
	got := Row("Ranch Hat Co", "=1+1", "")
	if len(got) != 3 || got[0] != "Ranch Hat Co" || got[1] != "'=1+1" || got[2] != "" {
		t.Fatalf("%q", got)
	}
}
