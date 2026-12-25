package main

import (
	"fmt"
	"os"
)

func main() {
	if _, err := fmt.Fprintln(os.Stderr, "risk-fraud-detection: CLI lands in a later commit"); err != nil {
		return
	}
}
