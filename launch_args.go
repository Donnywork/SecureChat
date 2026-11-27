package main

import (
	"errors"
	"flag"
	"io"
)

// The dev build registers the options consumed by the pinned Wails dev server.
var wailsDevFlags []string

func launchArgs(args, devFlags []string, stderr io.Writer) (name string, forward []string, err error) {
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
	for _, key := range devFlags {
		flags.Func(key, "Wails development option", func(value string) error {
			forward = append(forward, "-"+key+"="+value)
			return nil
		})
	}
	if err := flags.Parse(args); err != nil {
		return "", nil, err
	}
	if flags.NArg() != 0 {
		return "", nil, errors.New("unexpected positional argument")
	}
	return name, forward, nil
}
