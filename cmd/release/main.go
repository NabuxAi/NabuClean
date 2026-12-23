// Command release prepares and publishes a new version of NabuClean. It never sees the private key: the statement is
// signed wherever that key lives, and only the signature comes back.
//
//	release statement -exe out/NabuClean.exe -notes notes.json > statement.json
//	openssl pkeyutl -sign -inkey key.pem -rawin -in statement.json | base64 -w0      (where the key is)
//	release publish -exe out/NabuClean.exe -statement statement.json -signature "…" -to https://clean.nabuxai.com
package main

import (
	"bytes"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"mime/multipart"
	"net/http"
	"os"
	"strings"
	"time"
	"unicode/utf16"

	"nabuclean/internal/engine"
	"nabuclean/internal/release"
)

func main() {
	if err := run(os.Args[1:]); err != nil {
		fmt.Fprintln(os.Stderr, "release:", err)
		os.Exit(1)
	}
}

func run(args []string) error {
	if len(args) == 0 {
		return errors.New("statement or publish?")
	}
	fs := flag.NewFlagSet(args[0], flag.ExitOnError)
	exe := fs.String("exe", "out/NabuClean.exe", "the built program")
	notes := fs.String("notes", "", "what is new, a file like {\"en\": \"…\", \"fa\": \"…\"}")
	trial := fs.Bool("trial", false, "only to be tried: the website has it at its own address, but offers it to nobody")
	statement := fs.String("statement", "statement.json", "the statement that was signed")
	signature := fs.String("signature", "", "its signature, base64")
	to := fs.String("to", "https://clean.nabuxai.com", "the website")
	_ = fs.Parse(args[1:])
	switch args[0] {
	case "statement":
		return makeStatement(*exe, *notes, *trial)
	case "publish":
		return publish(*exe, *statement, *signature, *to)
	}
	return errors.New("statement or publish?")
}

func makeStatement(exe, notes string, trial bool) error {
	b, err := os.ReadFile(exe)
	if err != nil {
		return err
	}
	// a program that calls itself something else would be fetched again and again
	if !bytes.Contains(b, wide(engine.Version)) {
		return fmt.Errorf("%s does not say that it is version %s", exe, engine.Version)
	}
	sum := sha256.Sum256(b)
	r := release.Release{Version: engine.Version, SHA256: hex.EncodeToString(sum[:]), Size: int64(len(b)), Date: time.Now().UTC().Format("2006-01-02"), Trial: trial}
	if notes != "" {
		n, err := os.ReadFile(notes)
		if err != nil {
			return err
		}
		if err := json.Unmarshal(n, &r.Notes); err != nil {
			return err
		}
	}
	st, err := release.Statement(r)
	if err != nil {
		return err
	}
	_, err = os.Stdout.Write(st)
	return err
}

// wide is how Windows writes text into a program.
func wide(s string) []byte {
	b := []byte{}
	for _, c := range utf16.Encode([]rune("ProductVersion")) {
		b = append(b, byte(c), byte(c>>8))
	}
	b = append(b, 0, 0)
	for len(b)%4 != 2 { // the value begins at a multiple of four, counted with the six bytes in front of the name
		b = append(b, 0, 0)
	}
	for _, c := range utf16.Encode([]rune(s)) {
		b = append(b, byte(c), byte(c>>8))
	}
	return append(b, 0, 0)
}

func publish(exe, statement, signature, to string) error {
	st, err := os.ReadFile(statement)
	if err != nil {
		return err
	}
	sig, err := base64.StdEncoding.DecodeString(strings.TrimSpace(signature))
	if err != nil {
		return err
	}
	signed, err := json.Marshal(release.Signed{Statement: st, Signature: sig})
	if err != nil {
		return err
	}
	r, err := release.Open(signed, nil) // with the same keys that every program has
	if err != nil {
		return err
	}
	f, err := os.Open(exe)
	if err != nil {
		return err
	}
	defer f.Close()
	h := sha256.New()
	if n, err := io.Copy(h, f); err != nil || n != r.Size || hex.EncodeToString(h.Sum(nil)) != r.SHA256 {
		return errors.New("this is not the program that was signed")
	}
	if _, err := f.Seek(0, io.SeekStart); err != nil {
		return err
	}
	pr, pw := io.Pipe()
	m := multipart.NewWriter(pw)
	go func() {
		err := m.WriteField("release", string(signed))
		if err == nil {
			var part io.Writer
			if part, err = m.CreateFormFile("file", release.File); err == nil {
				_, err = io.Copy(part, f)
			}
		}
		if err == nil {
			err = m.Close()
		}
		pw.CloseWithError(err)
	}()
	res, err := http.Post(strings.TrimRight(to, "/")+"/api/release", m.FormDataContentType(), pr)
	if err != nil {
		return err
	}
	defer res.Body.Close()
	b, _ := io.ReadAll(io.LimitReader(res.Body, 4<<10))
	if res.StatusCode != http.StatusCreated {
		return fmt.Errorf("%s: %s", res.Status, strings.TrimSpace(string(b)))
	}
	if r.Trial {
		fmt.Printf("version %s can be tried: %s/download/%s/%s\n", r.Version, strings.TrimRight(to, "/"), r.Version, release.File)
		return nil
	}
	fmt.Printf("version %s is out on %s\n", r.Version, to)
	return nil
}
