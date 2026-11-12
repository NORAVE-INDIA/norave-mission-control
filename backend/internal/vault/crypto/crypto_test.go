package crypto

import (
	"bytes"
	"encoding/hex"
	"errors"
	"regexp"
	"testing"
)

func seq(n int) []byte {
	b := make([]byte, n)
	for i := range b {
		b[i] = byte(i)
	}
	return b
}

func otherKey() []byte {
	k := seq(KeyBytes)
	k[0] ^= 0xff
	return k
}

func sealed(t *testing.T, id, name string) Sealed {
	t.Helper()
	s, err := SealItem(seq(KeyBytes), id, name, []byte("hunter2"), []byte("my note"))
	if err != nil {
		t.Fatal(err)
	}
	return s
}

func TestItemRoundTrip(t *testing.T) {
	s := sealed(t, "id-1", "Gmail")
	v, n, err := OpenItem(seq(KeyBytes), "id-1", "Gmail", s)
	if err != nil || string(v) != "hunter2" || string(n) != "my note" {
		t.Fatalf("round trip: %q %q %v", v, n, err)
	}
	if bytes.Contains(s.ValueCiphertext, []byte("hunter2")) {
		t.Fatal("ciphertext holds the plain value")
	}
	if s.KeyVersion != 1 {
		t.Fatalf("key version %d", s.KeyVersion)
	}
}

func TestItemWithoutNotes(t *testing.T) {
	s, err := SealItem(seq(KeyBytes), "id-1", "x", []byte("v"), nil)
	if err != nil || s.NotesCiphertext != nil {
		t.Fatalf("no notes: %v %v", s.NotesCiphertext, err)
	}
	if _, n, err := OpenItem(seq(KeyBytes), "id-1", "x", s); err != nil || n != nil {
		t.Fatalf("open: %v %v", n, err)
	}
}

func TestItemFreshKeyEveryWrite(t *testing.T) {
	a, b := sealed(t, "id-1", "n"), sealed(t, "id-1", "n")
	if bytes.Equal(a.WrappedKey, b.WrappedKey) || bytes.Equal(a.ValueCiphertext, b.ValueCiphertext) {
		t.Fatal("two writes must not share a data key or ciphertext")
	}
}

func TestItemFailures(t *testing.T) {
	flip := func(b []byte) []byte { c := append([]byte{}, b...); c[len(c)/2] ^= 1; return c }
	cases := []struct {
		name   string
		master []byte
		id     string
		rowNm  string
		edit   func(*Sealed)
	}{
		{"wrong master key", otherKey(), "id-1", "Gmail", nil},
		{"moved to another id", seq(KeyBytes), "id-2", "Gmail", nil},
		{"renamed without re-encrypting", seq(KeyBytes), "id-1", "Gmail 2", nil},
		{"tampered value", seq(KeyBytes), "id-1", "Gmail", func(s *Sealed) { s.ValueCiphertext = flip(s.ValueCiphertext) }},
		{"tampered wrapped key", seq(KeyBytes), "id-1", "Gmail", func(s *Sealed) { s.WrappedKey = flip(s.WrappedKey) }},
		{"tampered notes", seq(KeyBytes), "id-1", "Gmail", func(s *Sealed) { s.NotesCiphertext = flip(s.NotesCiphertext) }},
		{"bad nonce", seq(KeyBytes), "id-1", "Gmail", func(s *Sealed) { s.ValueNonce = s.ValueNonce[:5] }},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			s := sealed(t, "id-1", "Gmail")
			if c.edit != nil {
				c.edit(&s)
			}
			if _, _, err := OpenItem(c.master, c.id, c.rowNm, s); !errors.Is(err, ErrDecrypt) {
				t.Fatalf("want ErrDecrypt, got %v", err)
			}
		})
	}
}

func TestNotesAreBoundSeparately(t *testing.T) {
	a, b := sealed(t, "id-1", "Gmail"), sealed(t, "id-1", "Gmail")
	// Same data key is needed to open the notes: notes from another write do not open.
	mixed := a
	mixed.NotesCiphertext, mixed.NotesNonce = b.NotesCiphertext, b.NotesNonce
	if _, _, err := OpenItem(seq(KeyBytes), "id-1", "Gmail", mixed); !errors.Is(err, ErrDecrypt) {
		t.Fatalf("notes of another write must not open: %v", err)
	}
	// And the value ciphertext is never accepted as notes.
	swapped := a
	swapped.NotesCiphertext, swapped.NotesNonce = a.ValueCiphertext, a.ValueNonce
	if _, _, err := OpenItem(seq(KeyBytes), "id-1", "Gmail", swapped); !errors.Is(err, ErrDecrypt) {
		t.Fatalf("value as notes must not open: %v", err)
	}
}

func TestSizeLimits(t *testing.T) {
	m := seq(KeyBytes)
	if _, err := SealItem(m, "i", "n", nil, nil); err == nil {
		t.Fatal("empty value must be refused")
	}
	if _, err := SealItem(m, "i", "n", make([]byte, MaxValueBytes+1), nil); err == nil {
		t.Fatal("over 8 KB value must be refused")
	}
	if _, err := SealItem(m, "i", "n", make([]byte, MaxValueBytes), nil); err != nil {
		t.Fatalf("exactly 8 KB is fine: %v", err)
	}
	if _, err := SealItem(m, "i", "n", []byte("v"), make([]byte, MaxValueBytes+1)); err == nil {
		t.Fatal("over 8 KB notes must be refused")
	}
}

func TestStoreSecretRoundTripAndBinding(t *testing.T) {
	key := seq(KeyBytes)
	ct, nonce, err := SealStoreSecret(key, "turnstile_secret_key", []byte("abc"))
	if err != nil {
		t.Fatal(err)
	}
	if pt, err := OpenStoreSecret(key, "turnstile_secret_key", ct, nonce); err != nil || string(pt) != "abc" {
		t.Fatalf("round trip: %q %v", pt, err)
	}
	if _, err := OpenStoreSecret(key, "turnstile_site_key", ct, nonce); !errors.Is(err, ErrDecrypt) {
		t.Fatal("a secret must not open under another name")
	}
	if _, err := OpenStoreSecret(otherKey(), "turnstile_secret_key", ct, nonce); !errors.Is(err, ErrDecrypt) {
		t.Fatal("wrong key must fail")
	}
}

// The shared test vector. The store repo's test holds the same four inputs and
// the same expected bytes, so the two implementations cannot drift apart.
const (
	vectorName       = "turnstile_secret_key"
	vectorPlaintext  = "test-secret-value"
	vectorCiphertext = "3367a56fe896a778ff24e3a6c7881418e6ff9af6a74a049b9421eef284bebc1853"
)

func TestStoreSecretTestVector(t *testing.T) {
	key, nonce := seq(KeyBytes), seq(NonceBytes)
	ct, err := sealWith(key, nonce, []byte(vectorPlaintext), aadStore+vectorName)
	if err != nil {
		t.Fatal(err)
	}
	if got := hex.EncodeToString(ct); got != vectorCiphertext {
		t.Fatalf("ciphertext+tag hex = %s", got)
	}
	pt, err := OpenStoreSecret(key, vectorName, ct, nonce)
	if err != nil || string(pt) != vectorPlaintext {
		t.Fatalf("open vector: %q %v", pt, err)
	}
}

func TestParseKey(t *testing.T) {
	good := "AAECAwQFBgcICQoLDA0ODxAREhMUFRYXGBkaGxwdHh8="
	if k, err := ParseKey(good); err != nil || !bytes.Equal(k, seq(32)) {
		t.Fatalf("good key: %v", err)
	}
	for _, bad := range []string{"", "not base64!!", "AAEC", good + "AA"} {
		if _, err := ParseKey(bad); err == nil {
			t.Errorf("%q must be refused", bad)
		}
	}
}

func TestNewIDIsUUIDv7(t *testing.T) {
	re := regexp.MustCompile(`^[0-9a-f]{8}-[0-9a-f]{4}-7[0-9a-f]{3}-[89ab][0-9a-f]{3}-[0-9a-f]{12}$`)
	seen := map[string]bool{}
	for i := 0; i < 50; i++ {
		id, err := NewID()
		if err != nil || !re.MatchString(id) || seen[id] {
			t.Fatalf("bad or repeated id %q %v", id, err)
		}
		seen[id] = true
	}
}
