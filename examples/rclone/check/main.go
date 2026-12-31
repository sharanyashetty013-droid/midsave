// Fails if any remote that was reported saved is missing from the config.
package main

import (
	"fmt"
	"os"
	"strings"
)

func main() {
	saved, _ := os.ReadFile("saved.txt")
	conf, _ := os.ReadFile("test.conf")
	names := strings.Fields(string(saved))
	for _, n := range names {
		if !strings.Contains(string(conf), "["+n+"]") {
			fmt.Printf("lost %s (%d were saved)", n, len(names))
			os.Exit(1)
		}
	}
}
