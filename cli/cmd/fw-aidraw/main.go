package main

import (
	"os"

	"fast-window-ai-draw-cli/internal/cli"
)

func main() {
	os.Exit(cli.New(os.Stdin, os.Stdout, os.Stderr).Run(os.Args[1:]))
}
