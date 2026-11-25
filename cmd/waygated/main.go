package main

import (
	"fmt"
	"os"

	"github.com/prorok210/waygate/internal/version"
	"github.com/prorok210/waygate/web"
)

func main() {
	os.Exit(run(os.Args[1:]))
}

func run(args []string) int {
	if len(args) > 0 && (args[0] == "version" || args[0] == "--version" || args[0] == "-v") {
		fmt.Printf("%s (web_embedded=%t)\n", version.String("waygated"), web.Embedded())
		return 0
	}
	fmt.Fprintln(os.Stderr, "usage: waygated <version|pki|admin|serve>")
	return 2
}
