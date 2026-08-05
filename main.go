package main

import (
	"fmt"
	"os"

	"workspace/cmd"
)

func main() {
	app, err := cmd.NewApp()
	if err != nil {
		fmt.Fprintf(os.Stderr, "Fatal setup error: %v\n", err)
		os.Exit(cmd.ExitConfigError)
	}

	exitCode := app.Run(os.Args[1:])
	os.Exit(exitCode)
}
