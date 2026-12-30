//go:build windows || (darwin && mac)

package main

import (
	"os"
	"path/filepath"
	"testing"
)

func TestDataDir(t *testing.T) {
	d := t.TempDir()
	program, own := filepath.Join(d, "NabuClean.exe"), filepath.Join(d, "NabuClean-data")
	if got := dataDir("usual", program); got != "usual" {
		t.Errorf("installed: %s", got)
	}
	if err := os.WriteFile(own, nil, 0o600); err != nil {
		t.Fatal(err)
	}
	if got := dataDir("usual", program); got != "usual" {
		t.Errorf("a file of that name: %s", got)
	}
	_ = os.Remove(own)
	if err := os.Mkdir(own, 0o700); err != nil {
		t.Fatal(err)
	}
	if got := dataDir("usual", program); got != own {
		t.Errorf("portable: %s", got)
	}
}
