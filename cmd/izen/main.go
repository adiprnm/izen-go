package main

import (
	"fmt"
	"os"

	izengo "github.com/adiprnm/izen-go"
)

func main() {
	if len(os.Args) < 2 {
		usage()
		os.Exit(1)
	}

	switch os.Args[1] {
	case "version", "-v", "--version":
		fmt.Printf("izen-go %s\n", izengo.Version)
	case "dev":
		fmt.Fprintln(os.Stderr, "izen dev: not implemented yet")
		os.Exit(1)
	case "generate", "g":
		if len(os.Args) < 3 {
			fmt.Fprintln(os.Stderr, "usage: izen generate <name>")
			os.Exit(1)
		}
		fmt.Fprintf(os.Stderr, "izen generate %s: not implemented yet\n", os.Args[2])
		os.Exit(1)
	case "help", "-h", "--help":
		usage()
	default:
		fmt.Fprintf(os.Stderr, "unknown command: %s\n", os.Args[1])
		usage()
		os.Exit(1)
	}
}

func usage() {
	fmt.Fprintln(os.Stderr, "usage: izen <command> [args]")
	fmt.Fprintln(os.Stderr, "commands: version, dev, generate <name>")
}
