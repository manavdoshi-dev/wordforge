// Package cli wires wordforge's pipeline (fetch -> extract -> infer -> generate
// -> rank -> emit) to a cobra command tree.
package cli

import (
	"context"
	"os"
	"os/signal"

	"github.com/spf13/cobra"
)

func newRootCmd() *cobra.Command {
	root := &cobra.Command{
		Use:           "wordforge",
		Short:         "Generate a target-tailored fuzzing wordlist from a site's own public assets",
		Long:          "wordforge studies a target's own HTML, JavaScript, sitemap and robots.txt,\ninfers the naming grammar it uses (casing, versioning, extensions, vocabulary),\nand emits a wordlist of paths and parameters tailored to that target.",
		SilenceUsage:  true,
		SilenceErrors: true,
	}
	root.AddCommand(newGenCmd())
	return root
}

// Execute runs the CLI with a context cancelled on the first interrupt signal.
func Execute() error {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt)
	defer stop()
	return newRootCmd().ExecuteContext(ctx)
}
