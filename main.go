// Copyright 2026 zyrxun0809. Licensed under Apache-2.0.

package main

import (
	"fmt"
	"os"

	"pokemon-tracker/internal/cli"
)

func main() {
	if err := cli.Execute(); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}
