package models

import (
	"errors"
	"strings"
)

// ValidateGitArg rejects strings that could inject git options (spaces, leading dash).
func ValidateGitArg(s string) error {
	if s == "" {
		return errors.New("empty argument")
	}
	if strings.HasPrefix(s, "-") {
		return errors.New("must not start with dash (possible option injection)")
	}
	if strings.Contains(s, " ") {
		return errors.New("must not contain spaces (possible option injection)")
	}
	return nil
}
