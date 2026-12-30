package engine

import (
	"os"
	"path/filepath"
	"strings"
)

// What the shared code asks every system. The answers for a Mac are in platform_mac.go.

const (
	anyCase        = true  // large and small letters in a path are the same
	closedPackages = false // folders like "Photos.photoslibrary" count as one file
)

var (
	upkeep     = windowsUpkeep
	checkOrder = windowsChecks
)

func (b *book) places() { b.windowsPlaces() }

func remove(p string) error { return os.Remove(p) }

// systemPlace names places of the system that no environment variable tells.
func systemPlace(string) bool { return false }

// usedInside: Windows itself refuses to delete what a program has open, so nobody has to ask first.
func usedInside(string) bool { return false }

func volumeName(p string) string { return strings.ToLower(filepath.VolumeName(p)) }

func freeOn(p string) int64 {
	for _, d := range drives() {
		if strings.EqualFold(d.Letter, filepath.VolumeName(p)) {
			return d.Free
		}
	}
	return -1
}
