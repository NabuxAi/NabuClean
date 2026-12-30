package engine

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"regexp"
	"strings"
	"time"
)

// The assistant: a language model behind our server says what a thing is and answers questions. It only gives advice.
// Nothing is asked before the user has allowed it once, and paths leave this computer without the name of the user.

var errAsk = errors.New("ask:off")

func (e *Engine) mayAsk() bool {
	e.mu.Lock()
	defer e.mu.Unlock()
	return e.settings.Ask
}

// Explanation says what an item is and whether it can go.
type Explanation struct {
	What    string `json:"what"`
	Safe    string `json:"safe"` // yes, care or no
	Why     string `json:"why"`
	Instead string `json:"instead,omitempty"`
}

func (e *Engine) explain(args json.RawMessage) (any, error) {
	if !e.mayAsk() {
		return nil, errAsk
	}
	var a struct {
		Lang, Kind, Name, About, Path string
		Bytes                         int64
	}
	if err := json.Unmarshal(args, &a); err != nil {
		return nil, err
	}
	var x Explanation
	err := askHome(context.Background(), "/api/explain", map[string]any{
		"lang": a.Lang, "os": platform, "kind": a.Kind, "name": anonymous(a.Name), "about": anonymous(a.About), "place": anonymous(a.Path), "mb": a.Bytes >> 20,
	}, &x)
	return x, worded(err)
}

// Advice is an answer with the pages of the program that help.
type Advice struct {
	Answer string   `json:"answer"`
	Open   []string `json:"open"`
}

func (e *Engine) ask(args json.RawMessage) (any, error) {
	if !e.mayAsk() {
		return nil, errAsk
	}
	var a struct {
		Lang     string          `json:"lang"`
		OS       string          `json:"os"`
		Question string          `json:"question"`
		Before   json.RawMessage `json:"before,omitempty"`
		Facts    json.RawMessage `json:"facts,omitempty"`
		Tools    json.RawMessage `json:"tools,omitempty"`
	}
	if err := json.Unmarshal(args, &a); err != nil {
		return nil, err
	}
	a.OS = platform
	var x Advice
	return &x, worded(askHome(context.Background(), "/api/ask", a, &x))
}

// worded gives the window a reason it has words for.
func worded(err error) error {
	switch {
	case err == nil:
		return nil
	case errors.Is(err, errBusy):
		return errors.New("ask:busy")
	}
	return errors.New("ask:offline")
}

var someone = regexp.MustCompile(`(?i)([\\/](?:users|home)[\\/])[^\\/]+`)

// anonymous takes the name of the user out of the paths in a text.
func anonymous(s string) string {
	if h := env("USERPROFILE"); h != "" {
		s = regexp.MustCompile(`(?i)`+regexp.QuoteMeta(h)+`([\\/]|$)`).ReplaceAllString(s, "~$1")
	}
	return strings.TrimSpace(someone.ReplaceAllString(s, "${1}…"))
}

// askHome puts a question to the first of our servers that answers.
func askHome(ctx context.Context, path string, question, answer any) error {
	b, err := json.Marshal(question)
	if err != nil {
		return err
	}
	last := errors.New("no server answered")
	for try := 0; try < 2; try++ {
		for _, home := range near() {
			err := func() error {
				c, cancel := context.WithTimeout(ctx, 75*time.Second)
				defer cancel()
				res, err := ask1(c, http.MethodPost, home+path, b)
				if err != nil {
					return err
				}
				defer res.Body.Close()
				if res.StatusCode == http.StatusTooManyRequests {
					return errBusy
				}
				if res.StatusCode != http.StatusOK {
					return fmt.Errorf("the server answered %d", res.StatusCode)
				}
				return json.NewDecoder(io.LimitReader(res.Body, 1<<20)).Decode(answer)
			}()
			if err == nil {
				return nil
			}
			if ctx.Err() != nil || errors.Is(err, errBusy) {
				return err
			}
			last = err
		}
	}
	return last
}
