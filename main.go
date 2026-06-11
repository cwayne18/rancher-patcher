package main

import (
	"log"
	"os"
	"strings"

	"github.com/cwayne18/rancher-patcher/internal/cmd"
)

func main() {
	log.SetFlags(0)

	app := cmd.BuildCLIApp()
	if err := app.Run(reorderArgs(os.Args)); err != nil {
		log.Fatal(err)
	}
}

// reorderArgs hoists boolean flags ahead of positional arguments so that the
// natural form "image-patch fleet --dry-run" works the same as
// "image-patch --dry-run fleet". urfave/cli v2 otherwise stops parsing flags at
// the first positional argument. All rancher-patcher flags are booleans, so a
// simple reorder is unambiguous: keep the leading command token, then place any
// flags, then the remaining positionals.
func reorderArgs(argv []string) []string {
	if len(argv) <= 1 {
		return argv
	}

	var command string
	commandFound := false
	var flags []string
	var positionals []string

	for _, tok := range argv[1:] {
		switch {
		case strings.HasPrefix(tok, "-"):
			flags = append(flags, tok)
		case !commandFound:
			command = tok
			commandFound = true
		default:
			positionals = append(positionals, tok)
		}
	}

	out := make([]string, 0, len(argv))
	out = append(out, argv[0])
	if commandFound {
		out = append(out, command)
	}
	out = append(out, flags...)
	out = append(out, positionals...)
	return out
}
