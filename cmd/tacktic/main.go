package main

import (
	"os"

	"github.com/advt3/tacktic/internal/cli"
)

func main() {
	os.Exit(cli.Run(os.Args[1:], os.Stdout, os.Stderr))
}
