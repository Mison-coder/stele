package main

import (
	"os"

	"stele/internal/cli"
)

func main() {
	os.Exit(cli.Run(os.Args[1:]))
}
