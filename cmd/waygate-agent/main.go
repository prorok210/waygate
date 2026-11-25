package main

import (
	"fmt"
	"os"

	"github.com/prorok210/waygate/internal/version"
)

func main() {
	os.Exit(run(os.Args[1:]))
}

func run(args []string) int {
	if len(args) > 0 && (args[0] == "version" || args[0] == "--version" || args[0] == "-v") {
		fmt.Println(version.String("waygate-agent"))
		return 0
	}
	fmt.Fprintln(os.Stderr, "usage: waygate-agent <version|serve>")
	return 2
}
