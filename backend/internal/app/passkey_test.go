package app_test

import (
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/binary"
	"encoding/json"
	"net/url"
	"testing"

	"github.com/go-webauthn/webauthn/protocol/webauthncbor"
)

// softKey stands in for Face ID: a passkey on a phone, answering the server's questions as a browser would.
type softKey struct {
	t      *testing.T
	key    *ecdsa.PrivateKey
	id     []byte
	user   []byte // the person's handle, given when the passkey was made
	origin string
	count  uint32 // 0 forever, like iCloud Keychain, unless counts
	counts bool
}

const (
	flagUP = 0x01 // a person was there
	flagUV = 0x04 // Face ID, Touch ID or the PIN checked who
	flagBE = 0x08 // may be backed up (iCloud Keychain)
	flagBS = 0x10 // is backed up
	flagAT = 0x40 // carries a new key

	faceID = flagUP | flagUV | flagBE | flagBS
)

var b64 = base64.RawURLEncoding

func newSoftKey(t *testing.T, origin string) *softKey {
	t.Helper()
	k, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	id := make([]byte, 16)
	if _, err := rand.Read(id); err != nil {
		t.Fatal(err)
	}
	return &softKey{t: t, key: k, id: id, origin: origin}
}

func (k *softKey) clientData(kind, challenge string) []byte {
	raw, err := json.Marshal(map[string]any{"type": kind, "challenge": challenge, "origin": k.origin, "crossOrigin": false})
	if err != nil {
		k.t.Fatal(err)
	}
	return raw
}

func (k *softKey) authData(flags byte, withKey bool) []byte {
	u, err := url.Parse(k.origin)
	if err != nil {
		k.t.Fatal(err)
	}
	rp := sha256.Sum256([]byte(u.Hostname()))
	out := append(rp[:], flags)
	if k.counts {
		k.count++
	}
	out = binary.BigEndian.AppendUint32(out, k.count)
	if withKey {
		out = append(out, make([]byte, 16)...) // no maker id, as passkeys send
		out = binary.BigEndian.AppendUint16(out, uint16(len(k.id)))
		out = append(out, k.id...)
		x, y := make([]byte, 32), make([]byte, 32)
		k.key.X.FillBytes(x)
		k.key.Y.FillBytes(y)
		cose, err := webauthncbor.Marshal(map[int]any{1: 2, 3: -7, -1: 1, -2: x, -3: y})
		if err != nil {
			k.t.Fatal(err)
		}
		out = append(out, cose...)
	}
	return out
}

// create answers the "add a passkey" question.
func (k *softKey) create(opts *resp, flags byte) map[string]any {
	k.t.Helper()
	user, err := b64.DecodeString(opts.str("publicKey", "user", "id"))
	if err != nil {
		k.t.Fatalf("user id: %v (%s)", err, opts.body)
	}
	k.user = user
	att, err := webauthncbor.Marshal(map[string]any{"fmt": "none", "attStmt": map[string]any{}, "authData": k.authData(flags|flagAT, true)})
	if err != nil {
		k.t.Fatal(err)
	}
	id := b64.EncodeToString(k.id)
	return map[string]any{
		"id": id, "rawId": id, "type": "public-key", "authenticatorAttachment": "platform", "clientExtensionResults": map[string]any{},
		"response": map[string]any{
			"clientDataJSON":    b64.EncodeToString(k.clientData("webauthn.create", opts.str("publicKey", "challenge"))),
			"attestationObject": b64.EncodeToString(att),
			"transports":        []string{"internal", "hybrid"},
		},
	}
}

// get answers a "sign in" or "confirm it is you" question.
func (k *softKey) get(opts *resp, flags byte) map[string]any {
	k.t.Helper()
	data := k.authData(flags, false)
	cd := k.clientData("webauthn.get", opts.str("publicKey", "challenge"))
	cdHash := sha256.Sum256(cd)
	digest := sha256.Sum256(append(append([]byte{}, data...), cdHash[:]...))
	sig, err := ecdsa.SignASN1(rand.Reader, k.key, digest[:])
	if err != nil {
		k.t.Fatal(err)
	}
	id := b64.EncodeToString(k.id)
	return map[string]any{
		"id": id, "rawId": id, "type": "public-key", "authenticatorAttachment": "platform", "clientExtensionResults": map[string]any{},
		"response": map[string]any{
			"clientDataJSON":    b64.EncodeToString(cd),
			"authenticatorData": b64.EncodeToString(data),
			"signature":         b64.EncodeToString(sig),
			"userHandle":        b64.EncodeToString(k.user),
		},
	}
}

// addPasskey takes p's signed in browser through Account settings: confirm, ask, answer.
func (e *env) addPasskey(p *person, b *browser, name string) *softKey {
	e.t.Helper()
	e.stepUp(p, b)
	opts := b.post("/v1/auth/passkeys/options", nil)
	if opts.code != 200 {
		e.t.Fatalf("add options: %d %s", opts.code, opts.body)
	}
	k := newSoftKey(e.t, e.baseURL)
	if r := b.post("/v1/auth/passkeys", map[string]any{"name": name, "credential": k.create(opts, faceID)}); r.code != 201 {
		e.t.Fatalf("add passkey: %d %s", r.code, r.body)
	}
	return k
}

// passkeySignIn signs a fresh browser in with k.
func (e *env) passkeySignIn(k *softKey, flags byte) (*resp, *browser) {
	e.t.Helper()
	b := e.newBrowser()
	opts := b.post("/v1/auth/passkey/sign-in/options", nil)
	if opts.code != 200 {
		e.t.Fatalf("sign in options: %d %s", opts.code, opts.body)
	}
	return b.post("/v1/auth/passkey/sign-in", map[string]any{"credential": k.get(opts, flags)}), b
}

func TestPasskeyAddSignInStepUpRemove(t *testing.T) {
	e := newEnv(t)
	p := e.join("editor")

	// Adding asks for a fresh confirmation first.
	if r := p.b.post("/v1/auth/passkeys/options", nil); r.code != 403 || r.errCode() != "STEP_UP_REQUIRED" {
		t.Fatalf("add without a fresh code: %d %s", r.code, r.body)
	}
	e.stepUp(p, p.b)
	opts := p.b.post("/v1/auth/passkeys/options", nil)
	if opts.code != 200 || opts.str("publicKey", "authenticatorSelection", "residentKey") != "required" ||
		opts.str("publicKey", "authenticatorSelection", "userVerification") != "required" || opts.str("publicKey", "rp", "name") != "NORAVÉ Mission Control" {
		t.Fatalf("add options: %d %s", opts.code, opts.body)
	}
	k := newSoftKey(t, e.baseURL)
	answer := k.create(opts, faceID)
	added := p.b.post("/v1/auth/passkeys", map[string]any{"name": "  Safari on iPhone\u0007  ", "credential": answer})
	if added.code != 201 || added.str("name") != "Safari on iPhone" {
		t.Fatalf("add: %d %s", added.code, added.body)
	}
	// The same answer again finds its question used up.
	if r := p.b.post("/v1/auth/passkeys", map[string]any{"name": "again", "credential": answer}); r.code != 401 || r.errCode() != "PASSKEY_FAILED" {
		t.Fatalf("add twice: %d %s", r.code, r.body)
	}
	list := p.b.get("/v1/auth/passkeys")
	items, _ := list.json["items"].([]any)
	if list.code != 200 || len(items) != 1 || items[0].(map[string]any)["name"] != "Safari on iPhone" {
		t.Fatalf("list: %d %s", list.code, list.body)
	}
	if n := e.queryInt(`SELECT count(*) FROM admin.audit_log WHERE actor_id = $1 AND action = 'auth.passkey_added'`, p.id); n != 1 {
		t.Fatalf("passkey added audit rows: %d", n)
	}

	// Sign in with Face ID: no email, no password, no code.
	in, b := e.passkeySignIn(k, faceID)
	if in.code != 200 || in.str("session", "user", "id") != p.id {
		t.Fatalf("passkey sign in: %d %s", in.code, in.body)
	}
	if r := b.get("/v1/auth/session"); r.code != 200 || r.str("user", "email") != p.email {
		t.Fatalf("session after passkey sign in: %d %s", r.code, r.body)
	}
	if n := e.queryInt(`SELECT count(*) FROM admin.audit_log WHERE actor_id = $1 AND action = 'auth.signed_in' AND after->>'method' = 'passkey'`, p.id); n != 1 {
		t.Fatalf("passkey sign in audit rows: %d", n)
	}

	// Signing in is not a fresh confirmation, so removing a passkey asks for one first.
	id := items[0].(map[string]any)["id"].(string)
	if r := b.del("/v1/auth/passkeys/" + id); r.code != 403 || r.errCode() != "STEP_UP_REQUIRED" {
		t.Fatalf("remove without a fresh code: %d %s", r.code, r.body)
	}

	// Confirming with Face ID opens the five minute window, so adding another passkey goes through. A sign in
	// question asked in another tab meanwhile keeps its own cookie, so neither answer takes the other's question.
	so := b.post("/v1/auth/step-up/passkey/options", nil)
	if so.code != 200 {
		t.Fatalf("step up options: %d %s", so.code, so.body)
	}
	si := b.post("/v1/auth/passkey/sign-in/options", nil)
	if r := b.post("/v1/auth/step-up/passkey", map[string]any{"credential": k.get(so, faceID)}); r.code != 200 || r.str("step_up_until") == "" {
		t.Fatalf("step up by passkey: %d %s", r.code, r.body)
	}
	if r := b.post("/v1/auth/passkeys/options", nil); r.code != 200 {
		t.Fatalf("add after a passkey step up: %d %s", r.code, r.body)
	}
	if r := b.post("/v1/auth/passkey/sign-in", map[string]any{"credential": k.get(si, faceID)}); r.code != 200 {
		t.Fatalf("the other tab's sign in: %d %s", r.code, r.body)
	}

	// Remove it: the phone's passkey no longer signs in, and removing twice finds nothing.
	if r := p.b.del("/v1/auth/passkeys/" + id); r.code != 204 {
		t.Fatalf("remove: %d %s", r.code, r.body)
	}
	if r := p.b.del("/v1/auth/passkeys/" + id); r.code != 404 {
		t.Fatalf("remove twice: %d %s", r.code, r.body)
	}
	if r, _ := e.passkeySignIn(k, faceID); r.code != 401 || r.errCode() != "PASSKEY_UNKNOWN" {
		t.Fatalf("sign in with a removed passkey: %d %s", r.code, r.body)
	}
	if n := e.queryInt(`SELECT count(*) FROM admin.audit_log WHERE actor_id = $1 AND action = 'auth.passkey_removed'`, p.id); n != 1 {
		t.Fatalf("passkey removed audit rows: %d", n)
	}
}

func TestPasskeyRefusals(t *testing.T) {
	e := newEnv(t)
	p := e.join("owner")
	q := e.join("viewer")
	kp := e.addPasskey(p, p.b, "Safari on iPhone")

	// A fake page on another address, and a passkey that skipped Face ID, are both refused.
	wrong := *kp
	wrong.origin = "https://norave-login.example"
	if r, _ := e.passkeySignIn(&wrong, faceID); r.code != 401 || r.errCode() != "PASSKEY_FAILED" {
		t.Fatalf("wrong address: %d %s", r.code, r.body)
	}
	if r, _ := e.passkeySignIn(kp, flagUP|flagBE|flagBS); r.code != 401 || r.errCode() != "PASSKEY_FAILED" {
		t.Fatalf("no device check: %d %s", r.code, r.body)
	}
	// A finish without its question (no cookie) is refused.
	if r := e.newBrowser().post("/v1/auth/passkey/sign-in", map[string]any{"credential": map[string]any{"id": "x"}}); r.code != 401 || r.errCode() != "PASSKEY_FAILED" {
		t.Fatalf("no question: %d %s", r.code, r.body)
	}

	// Someone without a passkey is told so; someone else's passkey cannot confirm for them.
	if r := q.b.post("/v1/auth/step-up/passkey/options", nil); r.code != 409 || r.errCode() != "NO_PASSKEY" {
		t.Fatalf("step up with none: %d %s", r.code, r.body)
	}
	e.addPasskey(q, q.b, "Chrome on Mac")
	so := q.b.post("/v1/auth/step-up/passkey/options", nil)
	if r := q.b.post("/v1/auth/step-up/passkey", map[string]any{"credential": kp.get(so, faceID)}); r.code != 401 || r.errCode() != "PASSKEY_FAILED" {
		t.Fatalf("someone else's passkey: %d %s", r.code, r.body)
	}

	// A copied key (its counter going back) is refused.
	counting := e.addPasskey(q, q.b, "Security key")
	counting.counts = true
	if r, _ := e.passkeySignIn(counting, faceID); r.code != 200 {
		t.Fatalf("counting key: %d %s", r.code, r.body)
	}
	counting.count = 0
	if r, _ := e.passkeySignIn(counting, faceID); r.code != 401 || r.errCode() != "PASSKEY_FAILED" {
		t.Fatalf("counter went back: %d %s", r.code, r.body)
	}

	// Ten at most.
	for range 8 {
		e.addPasskey(q, q.b, "More")
	}
	e.stepUp(q, q.b)
	if r := q.b.post("/v1/auth/passkeys/options", nil); r.code != 409 || r.errCode() != "TOO_MANY_PASSKEYS" {
		t.Fatalf("an 11th passkey: %d %s", r.code, r.body)
	}

	// One saved passkey that cannot be read still shows and can be removed, and the others keep working.
	e.exec(`UPDATE admin.passkeys SET credential = '{"id": 5}' WHERE staff_id = $1 AND name = 'Security key'`, q.id)
	list := q.b.get("/v1/auth/passkeys")
	items, _ := list.json["items"].([]any)
	if list.code != 200 || len(items) != 10 {
		t.Fatalf("list with an unreadable passkey: %d %s", list.code, list.body)
	}
	if r := q.b.post("/v1/auth/step-up/passkey/options", nil); r.code != 200 {
		t.Fatalf("step up with an unreadable passkey among the others: %d %s", r.code, r.body)
	}
	for _, it := range items {
		if m := it.(map[string]any); m["name"] == "Security key" {
			if r := q.b.del("/v1/auth/passkeys/" + m["id"].(string)); r.code != 204 {
				t.Fatalf("remove the unreadable passkey: %d %s", r.code, r.body)
			}
		}
	}

	// When the only passkey left cannot be read, confirming says there is none rather than failing.
	u := e.join("viewer")
	e.addPasskey(u, u.b, "Old phone")
	e.exec(`UPDATE admin.passkeys SET credential = '{"id": 5}' WHERE staff_id = $1`, u.id)
	if r := u.b.post("/v1/auth/step-up/passkey/options", nil); r.code != 409 || r.errCode() != "NO_PASSKEY" {
		t.Fatalf("step up with only an unreadable passkey: %d %s", r.code, r.body)
	}

	// A member who was turned off cannot sign in with a passkey.
	e.exec(`UPDATE admin.staff_users SET status = 'disabled' WHERE id = $1`, p.id)
	if r, _ := e.passkeySignIn(kp, faceID); r.code != 401 || r.errCode() != "PASSKEY_UNKNOWN" {
		t.Fatalf("disabled member: %d %s", r.code, r.body)
	}
}
