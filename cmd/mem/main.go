package main

import (
	"os"

	"mem/internal/cli"
)

func main() {
	os.Exit(cli.Run(os.Args[1:]))
}
