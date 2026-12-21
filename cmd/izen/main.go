package main

import (
	"os"

	"github.com/adiprnm/izen-go/internal/cli"
)

func main() {
	os.Exit(cli.Run(os.Args[1:]))
}
