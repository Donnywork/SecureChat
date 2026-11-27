package main

import (
	"errors"
	"path/filepath"
	"regexp"
)

var profileName = regexp.MustCompile(`^[a-z][a-z0-9-]{0,31}$`)

type launchProfile struct {
	dir, lockID, title string
}

func resolveProfile(dataRoot, name string) (launchProfile, error) {
	p := launchProfile{dir: dataRoot, lockID: "org.securechat.desktop", title: "Secure Chat"}
	if name == "" {
		return p, nil
	}
	if !profileName.MatchString(name) {
		return launchProfile{}, errors.New("profile must be 1–32 characters, start with a lowercase letter and use only lowercase letters, digits or hyphens")
	}
	// The prefix also keeps Windows device names such as 'con' usable.
	p.dir = filepath.Join(dataRoot, "profiles", "profile-"+name)
	p.lockID += ".profile." + name
	p.title += " — " + name
	return p, nil
}
