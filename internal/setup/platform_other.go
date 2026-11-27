//go:build !windows

package setup

import (
	"errors"
	"os"
)

func publishTextureArchive(staged, destination string) error {
	return os.Link(staged, destination)
}

func findGame() string    { return "" }
func findProfile() string { return "" }
func gameClosed() error   { return nil }
func lockSetup() (func(), error) {
	return nil, errors.New("installation is supported on Windows only")
}
