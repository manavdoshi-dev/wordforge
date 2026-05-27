// Command wordforge generates a target-tailored fuzzing wordlist from a site's
// own public assets.
package main

import (
	"fmt"
	"os"

	"github.com/manavdoshi-dev/wordforge/internal/cli"
)

func main() {
	if err := cli.Execute(); err != nil {
		fmt.Fprintln(os.Stderr, "wordforge:", err)
		os.Exit(1)
	}
}
