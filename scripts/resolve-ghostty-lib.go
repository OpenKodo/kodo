//go:build ignore

package main

import (
	"fmt"
	"os"

	ghostty "github.com/egoist/mygo/plugins/terminal"
)

func main() {
	p, err := ghostty.LibraryPath()
	if err != nil {
		os.Exit(1)
	}
	fmt.Print(p)
}
