//go:build !windows

package engine

import "testing"

func onWine() bool { return false }

// holdOpen lets another program hold the file until the answer is called.
func holdOpen(_ *testing.T, path string) func() {
	testHeld[path] = "Writer"
	return func() { delete(testHeld, path) }
}

func prepareMenu(*testing.T, *pc) bool { return false }
