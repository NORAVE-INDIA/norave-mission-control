package csvsafe

import "testing"

func TestCell(t *testing.T) {
	for in, want := range map[string]string{"a@b.c": "a@b.c", "=SUM(1)": "'=SUM(1)", "-1": "-1", "@x": "'@x", "+1+1": "'+1+1", " =1": "'" + " =1", "\n=1": "'\n=1", "  ": "  ", "": "", "ok - fine": "ok - fine",
		"+91 98765 43210": "+91 98765 43210", "+91-98765-43210": "+91-98765-43210", "+1 (415) 555.0100": "+1 (415) 555.0100", "98765 43210": "98765 43210",
		"- bring samples": "'- bring samples", "-1500.00": "-1500.00", "-12": "-12", "-1500.00+1": "'-1500.00+1", "-1e5": "'-1e5", "-.5": "'-.5", "+91 98765 43210 =1": "'+91 98765 43210 =1", "\t+91 98765 43210": "'\t+91 98765 43210",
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
