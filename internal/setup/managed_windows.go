package setup

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"syscall"
)

const managedPath = "Overrides/TS3-No-Store-Native-Managed.package"

func runHidden(ctx context.Context, program string, args ...string) error {
	command := exec.CommandContext(ctx, program, args...)
	command.SysProcAttr = &syscall.SysProcAttr{HideWindow: true}
	command.Stdout, command.Stderr = os.Stderr, os.Stderr
	err := command.Run()
	if ctx.Err() != nil {
		return ctx.Err()
	}
	return err
}

func buildManagedProfile(ctx context.Context, game, output string, report func(event)) (artifact, error) {
	return buildManagedWithOptions(ctx, game, output, defaultComponents, report)
}

func buildManagedWithOptions(ctx context.Context, game, output string, selected components, report func(event)) (artifact, error) {
	destination := filepath.Join(output, filepath.FromSlash(managedPath))
	report(event{Type: "step", Text: "Building the selected managed patches"})
	if err := buildExecutable(ctx, "build-managed-profile", "-input", filepath.Join(game, "Game", "Bin", "gameplay.package"),
		"-output", destination, "-ui="+strconv.FormatBool(selected.UI), "-ui-scale="+selected.interfaceScale(),
		"-no-store="+strconv.FormatBool(selected.NoStore)); err != nil {
		return artifact{}, err
	}
	sum, err := checksum(destination)
	return artifact{Path: managedPath, Source: destination, SHA: sum, Priority: 1080}, err
}
