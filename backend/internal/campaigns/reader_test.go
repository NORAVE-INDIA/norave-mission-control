package campaigns

import (
	"fmt"
	"regexp"
	"strings"
	"testing"
)

func TestPhoneOf(t *testing.T) {
	cases := []struct{ in, want string }{
		{"98765 43210", "+919876543210"},
		{"+91 98765-43210", "+919876543210"},
		{"09876543210", "+919876543210"},
		{"919876543210", "+919876543210"},
		{"0091 98765 43210", "+919876543210"},
		{"(987) 654-3210", "+919876543210"},
		{"+44 20 7946 0958", "+442079460958"},
		{"+1 (415) 555-0100", "+14155550100"},
		{"5876543210", ""},        // not an Indian mobile
		{"12345", ""},             // too short
		{"+1234567", ""},          // fewer than 8 digits after +
		{"+1234567890123456", ""}, // more than 15
		{"0161 2345678", ""},      // a landline without +
	}
	for _, c := range cases {
		if got := phoneOf(c.in); got != c.want {
			t.Errorf("phoneOf(%q) = %q, want %q", c.in, got, c.want)
		}
	}
}

func TestReadPeopleCSV(t *testing.T) {
	file := "Full Name,Email,Mobile,City\n" +
		"Asha Kaur,ASHA@Gmail.com ,98765 43210,Delhi\n" +
		"Ravi,ravi@x.in,,\n" +
		"\"Kaur, Simran\",,+91 91234 56789,\n" +
		"Nobody,not-an-email@,123,\n" +
		",,,\n" +
		"Meher,,,VIP\n" +
		"Asha again,asha@gmail.com,,\n"
	r, err := ReadPeople("list.csv", []byte(file))
	if err != nil {
		t.Fatal(err)
	}
	want := []Found{
		{Email: "asha@gmail.com", Phone: "+919876543210", Name: "Asha Kaur", Line: 2},
		{Email: "ravi@x.in", Name: "Ravi", Line: 3},
		{Phone: "+919123456789", Name: "Kaur, Simran", Line: 4},
	}
	if fmt.Sprint(r.People) != fmt.Sprint(want) {
		t.Errorf("people %+v\nwant %+v", r.People, want)
	}
	if r.Joined != 1 || len(r.Unread) != 2 || r.Unread[0].Line != 5 || r.Unread[1].Line != 7 || r.Rows != 7 {
		t.Errorf("joined %d, unread %+v, rows %d", r.Joined, r.Unread, r.Rows)
	}
}

func TestReadPeopleFirstAndLastNameAndTabs(t *testing.T) {
	r, err := ReadPeople("people.tsv", []byte("first name\tlast name\temail\nMeher\tGill\tmeher@y.com\n"))
	if err != nil || len(r.People) != 1 || r.People[0].Name != "Meher Gill" {
		t.Fatalf("%+v %v", r, err)
	}
}

func TestReadPeopleCSVWithoutHeader(t *testing.T) {
	r, err := ReadPeople("x.csv", []byte("asha@gmail.com,9876543210\nravi@x.in,\n"))
	if err != nil || len(r.People) != 2 || r.People[0].Phone != "+919876543210" || r.People[1].Line != 2 {
		t.Fatalf("%+v %v", r, err)
	}
}

func TestReadPeopleLines(t *testing.T) {
	file := "# Diwali list\n" +
		"\n" +
		"- Asha Kaur asha@gmail.com 98765 43210\n" +
		"| Ravi Singh | ravi@x.in |\n" +
		"call 99999 99 then\n" +
		"two at once: a@b.co, c@d.co\n" +
		"Just a sentence about the boots.\n" +
		"Hello there friend of mine today asha2@gmail.com\n"
	r, err := ReadPeople("list.md", []byte(file))
	if err != nil {
		t.Fatal(err)
	}
	want := []Found{
		{Email: "asha@gmail.com", Phone: "+919876543210", Name: "Asha Kaur", Line: 3},
		{Email: "ravi@x.in", Name: "Ravi Singh", Line: 4},
		{Email: "a@b.co", Line: 6},
		{Email: "c@d.co", Line: 6},
		{Email: "asha2@gmail.com", Line: 8}, // six words are not a name
	}
	if fmt.Sprint(r.People) != fmt.Sprint(want) {
		t.Errorf("people %+v\nwant %+v", r.People, want)
	}
	if len(r.Unread) != 1 || r.Unread[0].Line != 5 || r.Unread[0].Text != "call 99999 99 then" {
		t.Errorf("unread %+v", r.Unread)
	}
}

func TestReadPeopleVCF(t *testing.T) {
	file := "BEGIN:VCARD\r\nVERSION:3.0\r\nFN:Asha Kaur\r\nTEL;TYPE=CELL:+91 98765 43210\r\nEMAIL:asha@gmail.com\r\nEND:VCARD\r\n" +
		"BEGIN:VCARD\r\nFN:Ravi\r\nTEL:09123456789\r\nEND:VCARD\r\n" +
		"BEGIN:VCARD\r\nFN:Landline\r\nTEL:0161 222 333\r\nEND:VCARD\r\n"
	r, err := ReadPeople("contacts.vcf", []byte(file))
	if err != nil {
		t.Fatal(err)
	}
	want := []Found{
		{Email: "asha@gmail.com", Phone: "+919876543210", Name: "Asha Kaur", Line: 1},
		{Phone: "+919123456789", Name: "Ravi", Line: 7},
	}
	if fmt.Sprint(r.People) != fmt.Sprint(want) || len(r.Unread) != 1 || r.Unread[0].Line != 11 {
		t.Errorf("people %+v unread %+v", r.People, r.Unread)
	}
}

func TestReadPeopleJSON(t *testing.T) {
	file := `{"people":[{"name":"Asha Kaur","email":"asha@gmail.com"},{"first_name":"Ravi","last_name":"Singh","phone":"98765 43210"},{"note":"none"}]}`
	r, err := ReadPeople("export.json", []byte(file))
	if err != nil {
		t.Fatal(err)
	}
	want := []Found{
		{Email: "asha@gmail.com", Name: "Asha Kaur", Line: 1},
		{Phone: "+919876543210", Name: "Ravi Singh", Line: 2},
	}
	if fmt.Sprint(r.People) != fmt.Sprint(want) {
		t.Errorf("people %+v\nwant %+v", r.People, want)
	}
	if _, err := ReadPeople("bad.json", []byte(`{"people":[`)); err == nil {
		t.Error("a broken JSON file is read")
	}
}

// TestReadPeopleJoins: a person seen by email on one line and by number on another is one person once a line has both.
func TestReadPeopleJoins(t *testing.T) {
	file := "Asha asha@gmail.com\nAsha K 9876543210\nasha@gmail.com 9876543210\n"
	r, err := ReadPeople("x.txt", []byte(file))
	if err != nil {
		t.Fatal(err)
	}
	if len(r.People) != 1 || r.People[0].Email != "asha@gmail.com" || r.People[0].Phone != "+919876543210" || r.People[0].Name != "Asha" || r.Joined != 2 {
		t.Fatalf("%+v joined %d", r.People, r.Joined)
	}
}

func TestReadPeopleLimits(t *testing.T) {
	if _, err := ReadPeople("x.txt", nil); err == nil || !strings.Contains(err.Error(), "empty") {
		t.Errorf("empty file: %v", err)
	}
	if _, err := ReadPeople("x.xlsx", []byte("PK\x03\x04")); err == nil || !strings.Contains(err.Error(), "CSV") {
		t.Errorf("excel: %v", err)
	}
	big := strings.Repeat("a@b.co\n", MaxFileRows+1)
	if _, err := ReadPeople("x.txt", []byte(big)); err == nil || !strings.Contains(err.Error(), "5,000") {
		t.Errorf("too many rows: %v", err)
	}
	if _, err := ReadPeople("x.txt", []byte("\xff\xfe\x00b")); err == nil {
		t.Error("a file that is not text is read")
	}
	r, err := ReadPeople("x.txt", []byte("\xef\xbb\xbfAsha asha@gmail.com\n"))
	if err != nil || len(r.People) != 1 || r.People[0].Name != "Asha" {
		t.Errorf("a byte order mark: %+v %v", r, err)
	}
}

// FuzzReadPeople: any file is read without a crash, and everyone read has an email or a well formed number.
func FuzzReadPeople(f *testing.F) {
	f.Add("a.csv", []byte("name,email\nAsha,asha@gmail.com\n"))
	f.Add("a.vcf", []byte("BEGIN:VCARD\nFN:A\nTEL:9876543210\nEND:VCARD\n"))
	f.Add("a.json", []byte(`[{"email":"a@b.co","phone":9876543210}]`))
	f.Add("a.md", []byte("- Asha 98765 43210 asha@gmail.com\n"))
	phone := regexp.MustCompile(`^\+[0-9]{8,15}$`)
	f.Fuzz(func(t *testing.T, name string, b []byte) {
		r, err := ReadPeople(name, b)
		if err != nil {
			return
		}
		for _, p := range r.People {
			if (p.Email == "" && p.Phone == "") || (p.Phone != "" && !phone.MatchString(p.Phone)) || (p.Email != "" && !strings.Contains(p.Email, "@")) {
				t.Fatalf("bad person %+v", p)
			}
		}
	})
}
