package main

import (
	"fmt"
	"os"
)

var version = "dev"

func main() {
	if len(os.Args) == 2 && (os.Args[1] == "version" || os.Args[1] == "--version") {
		fmt.Println("route-kit", version)
		return
	}
	fmt.Fprintln(os.Stderr, "usage: route-kit version")
	os.Exit(2)
}
