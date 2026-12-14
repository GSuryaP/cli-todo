package main

import (
	"errors"
	"flag"
	"fmt"
	"os"
)

func main() {
	cmdFlags, err := NewCmdFlags()
	if err != nil {
		if errors.Is(err, flag.ErrHelp) {
			os.Exit(0)
		}
		os.Exit(2)
	}

	todos := Todos{}
	storage := NewStorage[Todos](cmdFlags.File)
	if err := storage.Load(&todos); err != nil {
		fmt.Fprintf(os.Stderr, "Error loading todos from %s: %v\n", cmdFlags.File, err)
		os.Exit(1)
	}

	if cmdFlags.Serve != "" {
		server := NewTodoServer(storage)
		if err := server.ListenAndServe(cmdFlags.Serve); err != nil {
			fmt.Fprintf(os.Stderr, "Error starting Web UI server: %v\n", err)
			os.Exit(1)
		}
		return
	}

	mutated, err := cmdFlags.Execute(&todos, os.Stdout)
	if err != nil {
		fmt.Fprintf(os.Stderr, "Error: %v\n", err)
		os.Exit(1)
	}

	if mutated {
		if err := storage.Save(todos); err != nil {
			fmt.Fprintf(os.Stderr, "Error saving todos to %s: %v\n", cmdFlags.File, err)
			os.Exit(1)
		}
	}
}
