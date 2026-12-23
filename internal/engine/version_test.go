package engine

import (
	"os"
	"strings"
	"testing"
)

// The version stands in two places: here and in what Windows shows about the file.
func TestVersion(t *testing.T) {
	b, err := os.ReadFile("../../winres/winres.json")
	if err != nil {
		t.Skip(err)
	}
	if s := string(b); strings.Count(s, `"`+Version+`"`) != 2 || strings.Count(s, `"`+Version+`.0"`) != 3 {
		t.Errorf("winres/winres.json does not say %s everywhere", Version)
	}
}
