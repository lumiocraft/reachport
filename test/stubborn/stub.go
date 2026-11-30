//go:build !windows

package main

import "fmt"

// stubborn only exists on Windows; this keeps "go vet ./..." working everywhere else.
func main() { fmt.Println("stubborn is a Windows-only test helper") }
