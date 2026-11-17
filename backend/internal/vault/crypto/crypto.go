// Package crypto is the Vault's encryption. Business records use envelope
// encryption (a fresh data key per write, wrapped by VAULT_MASTER_KEY), and
// every ciphertext is bound to its row so it opens nowhere else. Store secrets
// use one layer under STORE_SECRETS_KEY; the store repo reads them with a
// matching package and a shared test vector, so the two sides cannot drift.
package crypto

import (
	"crypto/aes"
	"crypto/cipher"
	"crypto/rand"
	"encoding/base64"
	"encoding/binary"
	"encoding/hex"
	"errors"
	"fmt"
	"strings"
	"time"
)

// Sizes and limits.
const (
	KeyBytes   = 32
	NonceBytes = 12
	// MaxValueBytes is the largest value or note the Vault stores.
	MaxValueBytes = 8 * 1024
	// KeyVersion is written with every row so keys can be rotated later.
	KeyVersion = 1
)

// Additional data prefixes. They are part of the stored format: changing one
// makes existing rows unreadable.
const (
	aadValue      = "norave.vault.v1|"
	aadWrappedKey = "norave.vault.dek.v1|"
	aadNotes      = "norave.vault.notes.v1|"
	aadStore      = "norave.store_secrets.v1|"
)

// ErrDecrypt is returned for every failure to open a ciphertext: wrong key,
// wrong row, renamed row or tampering. It never says which.
var ErrDecrypt = errors.New("could not decrypt")

// ParseKey decodes a base64 key of exactly 32 bytes.
func ParseKey(raw string) ([]byte, error) {
	key, err := base64.StdEncoding.DecodeString(strings.TrimSpace(raw))
	if err != nil || len(key) != KeyBytes {
		return nil, fmt.Errorf("key must be base64 of exactly %d bytes", KeyBytes)
	}
	return key, nil
}

// Keys are the two Vault keys.
type Keys struct {
	Master []byte // VAULT_MASTER_KEY, business records
	Store  []byte // STORE_SECRETS_KEY, store secrets
}

// Sealed is an encrypted business record value, ready to store.
type Sealed struct {
	ValueCiphertext []byte
	ValueNonce      []byte
	WrappedKey      []byte
	WrappedKeyNonce []byte
	NotesCiphertext []byte // nil when there are no notes
	NotesNonce      []byte
	KeyVersion      int32
}

// NewID returns a new uuidv7 string. The id is made before encryption so it
// can be bound into the ciphertext.
func NewID() (string, error) {
	var b [16]byte
	if _, err := rand.Read(b[:]); err != nil {
		return "", fmt.Errorf("create id: %w", err)
	}
	var ts [8]byte
	binary.BigEndian.PutUint64(ts[:], uint64(time.Now().UnixMilli())) //nolint:gosec // milliseconds since 1970 are never negative
	copy(b[:6], ts[2:])                                               // the 48 bit millisecond timestamp
	b[6] = b[6]&0x0f | 0x70
	b[8] = b[8]&0x3f | 0x80
	h := hex.EncodeToString(b[:])
	return h[0:8] + "-" + h[8:12] + "-" + h[12:16] + "-" + h[16:20] + "-" + h[20:], nil
}

func newGCM(key []byte) (cipher.AEAD, error) {
	if len(key) != KeyBytes {
		return nil, errors.New("encryption key must be 32 bytes")
	}
	block, err := aes.NewCipher(key)
	if err != nil {
		return nil, fmt.Errorf("create cipher: %w", err)
	}
	gcm, err := cipher.NewGCM(block)
	if err != nil {
		return nil, fmt.Errorf("create gcm: %w", err)
	}
	return gcm, nil
}

func seal(key, plaintext []byte, aad string) (ct, nonce []byte, err error) {
	nonce = make([]byte, NonceBytes)
	if _, err := rand.Read(nonce); err != nil {
		return nil, nil, fmt.Errorf("create nonce: %w", err)
	}
	ct, err = sealWith(key, nonce, plaintext, aad)
	return ct, nonce, err
}

func sealWith(key, nonce, plaintext []byte, aad string) ([]byte, error) {
	gcm, err := newGCM(key)
	if err != nil {
		return nil, err
	}
	return gcm.Seal(nil, nonce, plaintext, []byte(aad)), nil
}

func open(key, ct, nonce []byte, aad string) ([]byte, error) {
	gcm, err := newGCM(key)
	if err != nil {
		return nil, err
	}
	if len(nonce) != NonceBytes {
		return nil, ErrDecrypt
	}
	pt, err := gcm.Open(nil, nonce, ct, []byte(aad))
	if err != nil {
		return nil, ErrDecrypt
	}
	return pt, nil
}

func wipe(b []byte) {
	for i := range b {
		b[i] = 0
	}
}

// SealItem encrypts a value (and optional notes) for the row with this id and
// name. A fresh data key is made on every call.
func SealItem(master []byte, id, name string, value, notes []byte) (Sealed, error) {
	if len(value) == 0 || len(value) > MaxValueBytes || len(notes) > MaxValueBytes {
		return Sealed{}, errors.New("value size is not allowed")
	}
	dek := make([]byte, KeyBytes)
	if _, err := rand.Read(dek); err != nil {
		return Sealed{}, fmt.Errorf("create data key: %w", err)
	}
	defer wipe(dek)
	s := Sealed{KeyVersion: KeyVersion}
	var err error
	if s.ValueCiphertext, s.ValueNonce, err = seal(dek, value, aadValue+id+"|"+name); err != nil {
		return Sealed{}, err
	}
	if s.WrappedKey, s.WrappedKeyNonce, err = seal(master, dek, aadWrappedKey+id); err != nil {
		return Sealed{}, err
	}
	if len(notes) > 0 {
		if s.NotesCiphertext, s.NotesNonce, err = seal(dek, notes, aadNotes+id); err != nil {
			return Sealed{}, err
		}
	}
	return s, nil
}

// OpenItem decrypts a record. It fails when the row id or name differ from
// the ones the value was sealed for, when the master key is wrong, and when a
// single byte was changed.
func OpenItem(master []byte, id, name string, s Sealed) (value, notes []byte, err error) {
	dek, err := open(master, s.WrappedKey, s.WrappedKeyNonce, aadWrappedKey+id)
	if err != nil {
		return nil, nil, err
	}
	defer wipe(dek)
	value, err = open(dek, s.ValueCiphertext, s.ValueNonce, aadValue+id+"|"+name)
	if err != nil {
		return nil, nil, err
	}
	if len(s.NotesCiphertext) > 0 {
		if notes, err = open(dek, s.NotesCiphertext, s.NotesNonce, aadNotes+id); err != nil {
			return nil, nil, err
		}
	}
	return value, notes, nil
}

// SealStoreSecret encrypts a store secret under STORE_SECRETS_KEY, bound to its name.
func SealStoreSecret(key []byte, name string, plaintext []byte) (ct, nonce []byte, err error) {
	if len(plaintext) == 0 || len(plaintext) > MaxValueBytes {
		return nil, nil, errors.New("value size is not allowed")
	}
	return seal(key, plaintext, aadStore+name)
}

// OpenStoreSecret decrypts what SealStoreSecret produced for the same name.
func OpenStoreSecret(key []byte, name string, ct, nonce []byte) ([]byte, error) {
	return open(key, ct, nonce, aadStore+name)
}
