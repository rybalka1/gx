package main

import (
	"context"
	"fmt"
	"os"

	"github.com/rybalka1/gx/internal/gx"
)

func main() {
	app := gx.NewApp(os.Stdin, os.Stdout, os.Stderr)
	if err := app.Run(context.Background(), os.Args[1:]); err != nil {
		fmt.Fprintln(os.Stderr, "gx:", err)
		os.Exit(1)
	}
}
