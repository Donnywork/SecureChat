package main

import (
	"errors"
	"flag"
	"io"
)

func launchArgs(args []string, stderr io.Writer) (string, error) {
	var name string
	flags := flag.NewFlagSet("secure-chat", flag.ContinueOnError)
	flags.SetOutput(stderr)
	flags.Func("profile", "open a named local profile, e.g. --profile alice", func(value string) error {
		if value == "" {
			return errors.New("profile name cannot be empty")
		}
		if name != "" {
			return errors.New("profile specified more than once")
		}
		name = value
		return nil
	})
	if err := flags.Parse(args); err != nil {
		return "", err
	}
	if flags.NArg() != 0 {
		return "", errors.New("unexpected positional argument")
	}
	return name, nil
}
