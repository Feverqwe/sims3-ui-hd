//go:build !windows

package setup

import (
	"context"
	"errors"
	"io/fs"
)

func inferenceTools(_ context.Context, _ string, _ func(event)) (string, error) {
	return "", errors.New("the portable upscale tools require Windows")
}

func buildDLC(_ context.Context, _, _, _, _ string, _ fs.FS, _ func(event)) error {
	return errors.New("the portable add-on builder requires Windows")
}

func buildBaseComponents(_ context.Context, _, _, _ string, _ fs.FS, _ func(event)) error {
	return errors.New("the portable base builder requires Windows")
}

func buildManaged(_ context.Context, _, _, _ string, _ fs.FS, _ func(event)) error {
	return errors.New("the portable managed builder requires Windows")
}

func buildSelectedProfile(_ context.Context, _, _, _, _ string, _ fs.FS, _ components, _ installation, _ func(event)) (manifest, string, error) {
	return manifest{}, "", errors.New("the portable profile builder requires Windows")
}
