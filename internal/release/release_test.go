package release

import (
	"crypto/ed25519"
	"encoding/base64"
	"encoding/json"
	"errors"
	"strings"
	"testing"
)

var good = Release{Version: "1.0.1", SHA256: strings.Repeat("ab", 32), Size: 19 << 20, Date: "2026-12-23", Notes: map[string]string{"en": "New", "fa": "تازه"}}

func sign(t *testing.T, key ed25519.PrivateKey, statement []byte) []byte {
	t.Helper()
	b, err := json.Marshal(Signed{Statement: statement, Signature: ed25519.Sign(key, statement)})
	if err != nil {
		t.Fatal(err)
	}
	return b
}

func TestOpen(t *testing.T) {
	pub, key, _ := ed25519.GenerateKey(nil)
	spare, spareKey, _ := ed25519.GenerateKey(nil)
	_, stranger, _ := ed25519.GenerateKey(nil)
	keys := []string{base64.StdEncoding.EncodeToString(pub), base64.StdEncoding.EncodeToString(spare)}
	st, err := Statement(good)
	if err != nil {
		t.Fatal(err)
	}
	for name, k := range map[string]ed25519.PrivateKey{"main": key, "spare": spareKey} {
		r, err := Open(sign(t, k, st), keys)
		if err != nil || r.Version != "1.0.1" || r.Notes["fa"] != "تازه" {
			t.Errorf("%s key: %v %v", name, r, err)
		}
	}
	if _, err := Open(sign(t, stranger, st), keys); !errors.Is(err, ErrSignature) {
		t.Errorf("a stranger's signature: %v", err)
	}
	if _, err := Open(sign(t, key, st), []string{}); !errors.Is(err, ErrSignature) {
		t.Errorf("no keys at all: %v", err)
	}
	// one letter changed after signing
	var s Signed
	_ = json.Unmarshal(sign(t, key, st), &s)
	s.Statement = []byte(strings.Replace(string(s.Statement), "1.0.1", "9.0.1", 1))
	b, _ := json.Marshal(s)
	if _, err := Open(b, keys); !errors.Is(err, ErrSignature) {
		t.Errorf("a changed statement: %v", err)
	}
	// a genuine signature under something that is no version of this program
	for name, x := range map[string]string{
		"other product": strings.Replace(string(st), "NabuClean", "Other", 1),
		"no checksum":   strings.Replace(string(st), strings.Repeat("ab", 32), "ab", 1),
		"path":          strings.Replace(string(st), "1.0.1", "../../x", 1),
		"date":          strings.Replace(string(st), "2026-12-23", "soon", 1),
	} {
		if _, err := Open(sign(t, key, []byte(x)), keys); err == nil {
			t.Errorf("%s was accepted", name)
		}
	}
	for _, x := range []string{"", "{}", "null", "[]", `{"statement":"AA=="}`} {
		if _, err := Open([]byte(x), keys); err == nil {
			t.Errorf("%q was accepted", x)
		}
	}
}

func TestNewer(t *testing.T) {
	for _, c := range []struct {
		a, b string
		want bool
	}{
		{"1.0.1", "1.0.0", true}, {"1.0.10", "1.0.9", true}, {"1.1.0", "1.0.99", true}, {"2.0.0", "1.99.99", true},
		{"1.0.0", "1.0.0", false}, {"1.0.0", "1.0.1", false}, {"1.0.9", "1.0.10", false},
		{"", "1.0.0", false}, {"1.0", "1.0.0", false}, {"1.0.01", "1.0.0", false}, {"1.0.1", "", true}, {"v1.0.1", "1.0.0", false},
	} {
		if got := Newer(c.a, c.b); got != c.want {
			t.Errorf("Newer(%q, %q) = %v", c.a, c.b, got)
		}
	}
}

func TestStatement(t *testing.T) {
	for name, change := range map[string]func(*Release){
		"version": func(r *Release) { r.Version = "1.0" }, "size": func(r *Release) { r.Size = MaxSize + 1 }, "empty": func(r *Release) { r.Size = 0 },
		"notes": func(r *Release) { r.Notes = map[string]string{"en": strings.Repeat("x", 5000)} },
	} {
		r := good
		change(&r)
		if _, err := Statement(r); err == nil {
			t.Errorf("%s was accepted", name)
		}
	}
}

func TestKeys(t *testing.T) {
	seen := map[string]bool{}
	for _, k := range Keys {
		if b, err := base64.StdEncoding.DecodeString(k); err != nil || len(b) != ed25519.PublicKeySize || seen[k] {
			t.Errorf("%s is no key", k)
		}
		seen[k] = true
	}
	if len(seen) < 2 {
		t.Error("there has to be a spare key")
	}
}
