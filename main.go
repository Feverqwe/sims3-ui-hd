package main

import (
	"errors"
	"flag"
	"fmt"
	"os"

	"github.com/Feverqwe/sims3-ui-hd/internal/setup"
)

var version = "dev"

func main() {
	if len(os.Args) > 1 && os.Args[1] == "setup" {
		os.Exit(setup.Run(os.Args[2:], os.Stdin, os.Stdout, originalEXEHash, installerInputs))
	}
	if err := run(os.Args[1:]); err != nil {
		fmt.Fprintln(os.Stderr, err)
		var missing textureCacheMiss
		if errors.As(err, &missing) {
			os.Exit(setup.TextureCacheMissExit)
		}
		os.Exit(1)
	}
}

func run(args []string) error {
	if len(args) == 1 && args[0] == "--version" {
		fmt.Println(version)
		return nil
	}
	if len(args) > 0 && args[0] == "build" {
		return runBuild(args[1:])
	}
	if len(args) > 0 && args[0] == "build-native-profile" {
		return runBuildNativeProfile(args[1:])
	}
	if len(args) > 0 && args[0] == "build-managed-profile" {
		return runManagedProfileBuild(args[1:])
	}
	if len(args) > 0 && args[0] == "build-cached-textures" {
		return runTextureCacheBuild(args[1:])
	}
	if len(args) > 0 && args[0] == "build-base-thumbnails" {
		return runBaseThumbnailCacheBuild(args[1:])
	}
	if len(args) > 0 && args[0] == "build-dlc-archives" {
		return runDLCArchiveBuild(args[1:])
	}
	if len(args) > 0 && args[0] == "build-layout-profile" {
		return runBuildLayoutProfile(args[1:])
	}
	if len(args) > 0 && args[0] == "patch-startup" {
		return runPatchStartup(args[1:])
	}
	if len(args) > 0 && args[0] == "patch-grouped-density" {
		return runPatchGroupedDensity(args[1:])
	}
	if len(args) > 0 && args[0] == "patch-routing-queue" {
		return runPatchRoutingQueue(args[1:])
	}
	if len(args) == 0 || args[0] != "fix-4k" {
		return fmt.Errorf("usage: sims3-ui-hd <build|fix-4k|build-layout-profile|patch-startup|patch-routing-queue> [options]")
	}
	flags := flag.NewFlagSet("fix-4k", flag.ContinueOnError)
	input := flags.String("input", "", "original Steam TS3W.exe with optional offline and intro-skip fixes")
	output := flags.String("output", "", "path for a new patched executable")
	if err := flags.Parse(args[1:]); err != nil {
		return err
	}
	if *input == "" || *output == "" || flags.NArg() != 0 {
		return fmt.Errorf("fix-4k requires -input and -output")
	}

	image, err := os.ReadFile(*input)
	if err != nil {
		return err
	}
	image, err = patch4K(image)
	if err != nil {
		return err
	}
	if err := writeNewFile(*output, image); err != nil {
		return err
	}
	fmt.Printf("Built patched executable: %s\n", *output)
	return nil
}

func writeNewFile(path string, data []byte) error {
	file, err := os.OpenFile(path, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0755)
	if err != nil {
		return err
	}
	_, writeErr := file.Write(data)
	closeErr := file.Close()
	if writeErr != nil || closeErr != nil {
		os.Remove(path)
		if writeErr != nil {
			return writeErr
		}
		return closeErr
	}
	return nil
}
