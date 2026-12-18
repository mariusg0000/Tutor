// Command tutor-server is the runnable entry point for the Tutor server. It
// parses the command line, loads the validated configuration, and dispatches
// to the serve, auth, or user administration flows.
package main

import (
	"fmt"
	"os"

	"tutor-server/internal/app"
	"tutor-server/internal/cli"
	"tutor-server/internal/config"
	"tutor-server/internal/persistence"
)

func main() {
	path, perr := config.DefaultPath()
	if perr != nil {
		fmt.Fprintln(os.Stderr, perr)
		os.Exit(1)
	}
	cfg, err := config.Load(path)
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
	command, rest, err := cli.Parse(os.Args[1:])
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
	switch command {
	case cli.CommandServe:
		err = app.Run(cfg, path)
	case cli.CommandAuthChatGpt:
		err = cli.RunAuth(path, cfg)
	default:
		db, dbErr := persistence.Connect(cfg.DatabasePath)
		if dbErr != nil {
			fmt.Fprintln(os.Stderr, dbErr)
			os.Exit(1)
		}
		defer db.Close()
		err = cli.RunAdmin(db, path, cfg, command, rest)
	}
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}
