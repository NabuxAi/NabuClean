// Package release says what a published version of NabuClean is and how one proves that it is genuine.
//
// A version is a statement (number, checksum, size, date, notes) with an Ed25519 signature. The private key lies on
// one server of the owner and nowhere else: not in this repository, not on the website, not on a build machine.
// The website and the program carry only the public keys. Whoever takes over the website can hold an update back,
// but cannot slip a program of his own to anybody.
package release

import (
	"crypto/ed25519"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"regexp"
	"strconv"
	"strings"
	"time"
)

// Keys are the public keys that may sign a version: the one in use and a spare one kept somewhere else, so that a lost
// key can be replaced by an update. The private keys are in no repository and never leave the computers they were made on.
var Keys = []string{
	"h77vdt8zGyaYrlJhqW8/wjy/3KewAMM8q+dMin4+fZE=",
	"6BZt1m1cFOt8ydJe592eSSvFsxDDCiDiDKhzAYdZLmo=",
}

// File is the name under which the program is handed out.
const File = "NabuClean.exe"

// MaxSize is the largest program anybody accepts.
const MaxSize = 120 << 20

const product = "NabuClean"

// Release is what the owner of the key says about one version.
type Release struct {
	Product string            `json:"product"`
	Version string            `json:"version"`
	SHA256  string            `json:"sha256"`
	Size    int64             `json:"size"`
	Date    string            `json:"date"`
	Notes   map[string]string `json:"notes,omitempty"` // what is new, by language
	Trial   bool              `json:"trial,omitempty"` // to be tried first: it has an address, but is offered to nobody
}

// Signed is what travels: the statement byte for byte as it was signed, and the signature.
type Signed struct {
	Statement []byte `json:"statement"`
	Signature []byte `json:"signature"`
}

var (
	number   = regexp.MustCompile(`^(0|[1-9]\d{0,3})\.(0|[1-9]\d{0,3})\.(0|[1-9]\d{0,3})$`)
	checksum = regexp.MustCompile(`^[0-9a-f]{64}$`)

	// ErrSignature means that nobody with a known key vouches for this version.
	ErrSignature = errors.New("the signature does not fit")
)

// Statement writes down a version, ready to be signed.
func Statement(r Release) ([]byte, error) {
	r.Product = product
	if err := r.check(); err != nil {
		return nil, err
	}
	return json.Marshal(r)
}

func (r *Release) check() error {
	switch _, err := time.Parse("2006-01-02", r.Date); {
	case r.Product != product:
		return errors.New("this is another product")
	case !number.MatchString(r.Version):
		return fmt.Errorf("%q is not a version number", r.Version)
	case !checksum.MatchString(r.SHA256):
		return errors.New("the checksum is missing")
	case r.Size < 1 || r.Size > MaxSize:
		return errors.New("the size is wrong")
	case err != nil:
		return errors.New("the date is wrong")
	}
	for l, s := range r.Notes {
		if len(l) != 2 || len(s) > 4000 {
			return errors.New("the notes are too long")
		}
	}
	return nil
}

// Open checks the signature first and only then reads what was signed. keys nil means Keys.
func Open(b []byte, keys []string) (*Release, error) {
	if keys == nil {
		keys = Keys
	}
	var s Signed
	if err := json.Unmarshal(b, &s); err != nil {
		return nil, err
	}
	genuine := false
	for _, k := range keys {
		p, err := base64.StdEncoding.DecodeString(strings.TrimSpace(k))
		if err != nil || len(p) != ed25519.PublicKeySize {
			continue
		}
		genuine = genuine || ed25519.Verify(p, s.Statement, s.Signature)
	}
	if !genuine {
		return nil, ErrSignature
	}
	var r Release
	if err := json.Unmarshal(s.Statement, &r); err != nil {
		return nil, err
	}
	return &r, r.check()
}

// Newer tells whether version a comes after version b. Something that is not a version number is never newer.
func Newer(a, b string) bool {
	x, y := number.FindStringSubmatch(a), number.FindStringSubmatch(b)
	if x == nil {
		return false
	}
	if y == nil {
		return true
	}
	for i := 1; i < 4; i++ {
		m, _ := strconv.Atoi(x[i])
		n, _ := strconv.Atoi(y[i])
		if m != n {
			return m > n
		}
	}
	return false
}
