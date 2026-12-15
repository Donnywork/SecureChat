package main

import (
	"errors"
	"flag"
	"io"
)

type launchOptions struct {
	profile, vaultFile string
	restore            bool
}

func launchArgs(args []string, stderr io.Writer) (launchOptions, error) {
	var opts launchOptions
	flags := flag.NewFlagSet("secure-chat", flag.ContinueOnError)
	flags.SetOutput(stderr)
	flags.Func("profile", "open a named local profile, e.g. --profile alice", func(value string) error {
		if value == "" {
			return errors.New("profile name cannot be empty")
		}
		if opts.profile != "" {
			return errors.New("profile specified more than once")
		}
		opts.profile = value
		return nil
	})
	flags.Func("vault", "open an existing vault by its bootstrap file", func(file string) error {
		if file == "" || opts.vaultFile != "" {
			return errors.New("specify one vault bootstrap file")
		}
		opts.vaultFile = file
		return nil
	})
	flags.BoolVar(&opts.restore, "restore", false, "start in backup restore on the setup screen")
	if err := flags.Parse(args); err != nil {
		return launchOptions{}, err
	}
	if flags.NArg() != 0 {
		return launchOptions{}, errors.New("unexpected positional argument")
	}
	if opts.vaultFile != "" && (opts.profile != "" || opts.restore) {
		return launchOptions{}, errors.New("choose a profile or a vault file")
	}
	return opts, nil
}
