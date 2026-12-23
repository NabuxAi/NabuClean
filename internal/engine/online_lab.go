//go:build lab

package engine

import (
	"os"
	"strings"
)

// Only in test builds (-tags lab): another server and another key, to try a whole update without the real ones.
func init() {
	if h := os.Getenv("NABUCLEAN_LAB_HOME"); h != "" {
		homes, signers = strings.Split(h, ","), strings.Split(os.Getenv("NABUCLEAN_LAB_KEY"), ",")
	}
}
