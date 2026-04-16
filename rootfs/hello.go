package main

import (
	"fmt"
	"os"
)

func main() {
	fmt.Println("Hello from the Gilang container image!")
	fmt.Printf("Container PID: %d\n", os.Getpid())
	fmt.Printf("Command: %v\n", os.Args)
	fmt.Printf("Working directory: %s\n", mustGetwd())
}

func mustGetwd() string {
	dir, err := os.Getwd()
	if err != nil {
		return "unknown"
	}
	return dir
}
