package main

import (
	"embed"
	"errors"
	"flag"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
)

//go:embed mods/no-store/Build.ps1 mods/no-store/NoStorePatcher.cs
var noStoreBuildFiles embed.FS

func runBuild(args []string) error {
	flags := flag.NewFlagSet("build", flag.ContinueOnError)
	fix4K := flags.Bool("fix-4k", false, "fix PNG decoding leaks and reject incomplete Store thumbnails")
	fixFeaturedPNG := flags.Bool("fix-featured-png", false, "discard incomplete Store PNG downloads before caching them")
	offline := flags.Bool("offline", false, "disable the game's WinINet sessions for fast exit")
	skipIntro := flags.Bool("skip-intro", false, "skip the startup movies")
	noStore := flags.Bool("no-store", false, "build a separate No Store package")
	input := flags.String("input", "", "verified Steam TS3W.exe for the selected executable fixes")
	output := flags.String("output", "", "path for the new patched executable")
	game := flags.String("game", "", "Windows Sims 3 installation directory for No Store")
	cecil := flags.String("cecil", "", "path to Mono.Cecil.dll for No Store")
	library := flags.String("dbpf-library", "", "directory containing the extracted s3pi DLLs for No Store")
	uiOverride := flags.String("ui-override", "", "effective managed UI package for the HD variant of No Store")
	noStoreOutput := flags.String("no-store-output", "", "path for the new No Store package")
	if err := flags.Parse(args); err != nil {
		return err
	}
	executable := *fix4K || *fixFeaturedPNG || *offline || *skipIntro
	if flags.NArg() != 0 || (!executable && !*noStore) {
		return fmt.Errorf("build requires at least one of -fix-4k, -fix-featured-png, -offline, -skip-intro or -no-store")
	}
	if executable {
		if *input == "" || *output == "" {
			return fmt.Errorf("the executable options require -input and -output")
		}
	} else if *input != "" || *output != "" {
		return fmt.Errorf("-input and -output require an executable option")
	}
	if *noStore {
		if *game == "" || *cecil == "" || *library == "" || *noStoreOutput == "" {
			return fmt.Errorf("-no-store requires -game, -cecil, -dbpf-library and -no-store-output")
		}
		if runtime.GOOS != "windows" {
			return fmt.Errorf("-no-store requires Windows")
		}
	} else if *game != "" || *cecil != "" || *library != "" || *uiOverride != "" || *noStoreOutput != "" {
		return fmt.Errorf("the No Store build arguments require -no-store")
	}

	if executable {
		image, err := os.ReadFile(*input)
		if err != nil {
			return err
		}
		if *fix4K {
			image, err = patch4K(image)
			if err != nil {
				return err
			}
		}
		if *offline || *skipIntro {
			if err := patchStartup(image, *offline, *skipIntro); err != nil {
				return err
			}
		}
		if *fixFeaturedPNG && !*fix4K {
			image, err = patchFeaturedPNGDownload(image)
			if err != nil {
				return err
			}
		}
		if err := writeNewFile(*output, image); err != nil {
			return err
		}
	}
	if *noStore {
		if err := buildNoStore(*game, *cecil, *library, *uiOverride, *noStoreOutput); err != nil {
			if executable {
				if cleanup := os.Remove(*output); cleanup != nil {
					return errors.Join(err, fmt.Errorf("remove incomplete build output: %w", cleanup))
				}
			}
			return err
		}
	}
	if executable {
		fmt.Printf("Built patched executable: %s\n", *output)
	}
	return nil
}

func buildNoStore(game, cecil, library, uiOverride, output string) error {
	systemRoot := os.Getenv("SystemRoot")
	if systemRoot == "" {
		return fmt.Errorf("SystemRoot is unavailable")
	}
	temp, err := os.MkdirTemp("", "sims3-no-store-")
	if err != nil {
		return err
	}
	defer os.RemoveAll(temp)
	for _, name := range []string{"Build.ps1", "NoStorePatcher.cs"} {
		data, err := noStoreBuildFiles.ReadFile("mods/no-store/" + name)
		if err != nil {
			return err
		}
		if err := writeNewFile(filepath.Join(temp, name), data); err != nil {
			return err
		}
	}
	powershell := filepath.Join(systemRoot, "System32", "WindowsPowerShell", "v1.0", "powershell.exe")
	args := []string{"-NoProfile", "-NonInteractive", "-ExecutionPolicy", "Bypass", "-File", filepath.Join(temp, "Build.ps1"),
		"-Game", game, "-Cecil", cecil, "-DBPFLibrary", library, "-Output", output}
	if uiOverride != "" {
		args = append(args, "-UIOverride", uiOverride)
	}
	cmd := exec.Command(powershell, args...)
	cmd.Stdout, cmd.Stderr = os.Stdout, os.Stderr
	if err := cmd.Run(); err != nil {
		return fmt.Errorf("No Store build: %w", err)
	}
	return nil
}
