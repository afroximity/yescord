//go:build !windows

package main

import (
	"fmt"
	"os"
)

func main() {
	fmt.Fprintln(os.Stderr, "this program runs on Windows only; build with GOOS=windows")
	os.Exit(1)
}
