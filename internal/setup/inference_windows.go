package setup

import (
	"archive/zip"
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"syscall"
)

const (
	pythonFolder = "python-3.12.10"
	pythonURL    = "https://api.nuget.org/v3-flatcontainer/python/3.12.10/python.3.12.10.nupkg"
	pythonSHA    = "0eb85c2dfccccf1b17352de4c397f69194035b7d37149eacc16f1147d93de3b8"
)

func extractPython(ctx context.Context, archive, target string) error {
	source, err := zip.OpenReader(archive)
	if err != nil {
		return err
	}
	defer source.Close()
	stage, err := os.MkdirTemp(filepath.Dir(target), ".python-")
	if err != nil {
		return err
	}
	defer os.RemoveAll(stage)
	for _, entry := range source.File {
		name, tools := strings.CutPrefix(entry.Name, "tools/")
		if !tools || !entry.Mode().IsRegular() {
			continue
		}
		destination, err := within(stage, name)
		if err != nil {
			return err
		}
		if err := os.MkdirAll(filepath.Dir(destination), 0755); err != nil {
			return err
		}
		file, err := os.OpenFile(destination, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0644)
		if err != nil {
			return err
		}
		input, err := entry.Open()
		if err != nil {
			file.Close()
			return err
		}
		_, copyErr := io.Copy(file, contextReader{Context: ctx, Reader: input})
		if err := errors.Join(copyErr, input.Close(), file.Close()); err != nil {
			return err
		}
	}
	if _, err := os.Stat(filepath.Join(stage, "python.exe")); err != nil {
		return fmt.Errorf("missing Python interpreter in the package: %w", err)
	}
	return os.Rename(stage, target)
}

func runPython(ctx context.Context, python, temp string, args ...string) error {
	command := exec.CommandContext(ctx, python, append([]string{"-I", "-u", "-B"}, args...)...)
	command.Dir = filepath.Dir(python)
	command.SysProcAttr = &syscall.SysProcAttr{HideWindow: true}
	if temp != "" {
		command.Env = append(command.Environ(), "TEMP="+temp, "TMP="+temp)
	}
	command.Stdout, command.Stderr = os.Stderr, os.Stderr
	if err := command.Run(); err != nil && ctx.Err() != nil {
		return ctx.Err()
	} else {
		return err
	}
}

func inferenceTools(ctx context.Context, cache string, report func(event)) (string, error) {
	root, err := resolvedDirectory(cache, true)
	if err != nil {
		return "", err
	}
	dir, err := within(root, "SetupDependencies")
	if err != nil {
		return "", err
	}
	pythonDir, err := within(root, "SetupDependencies/"+pythonFolder)
	if err != nil {
		return "", err
	}
	python := filepath.Join(pythonDir, "python.exe")
	if _, err := os.Stat(python); errors.Is(err, os.ErrNotExist) {
		archive := filepath.Join(dir, pythonFolder+".zip")
		if err := cacheDownload(ctx, archive, pythonURL, pythonSHA, 32<<20, func() {
			report(event{Type: "step", Text: "Downloading portable Python"})
		}); err != nil {
			return "", err
		}
		report(event{Type: "step", Text: "Preparing portable Python"})
		if err := extractPython(ctx, archive, pythonDir); err != nil {
			return "", err
		}
	} else if err != nil {
		return "", err
	}

	// Check the portable runtime before handing it uncached model textures.
	const check = "import PIL, numpy, scipy, safetensors, spandrel, torch, torchvision"
	marker := filepath.Join(pythonDir, "sims3-cu130-v1.ready")
	if _, err := os.Stat(marker); err == nil {
		if err := runPython(ctx, python, "", "-c", check); err == nil {
			return python, nil
		}
	} else if !errors.Is(err, os.ErrNotExist) {
		return "", err
	}
	temp, err := os.MkdirTemp(dir, ".pip-")
	if err != nil {
		return "", err
	}
	defer os.RemoveAll(temp)
	install := func(index string, packages ...string) error {
		args := []string{"-m", "pip", "--isolated", "--disable-pip-version-check", "install", "--no-input",
			"--only-binary=:all:", "--cache-dir", filepath.Join(dir, "pip-cache"), "--index-url", index}
		return runPython(ctx, python, temp, append(args, packages...)...)
	}
	report(event{Type: "step", Text: "Installing the NVIDIA upscale tools (several GB)"})
	if err := install("https://download.pytorch.org/whl/cu130", "torch==2.9.1+cu130", "torchvision==0.24.1+cu130"); err != nil {
		return "", fmt.Errorf("installing the NVIDIA upscale tools: %w", err)
	}
	report(event{Type: "step", Text: "Installing the image-processing tools"})
	if err := install("https://pypi.org/simple", "numpy==2.5.4", "Pillow==13.0.0", "scipy==1.18.1",
		"safetensors==0.8.0", "spandrel==0.4.2"); err != nil {
		return "", fmt.Errorf("installing the image-processing tools: %w", err)
	}
	if err := runPython(ctx, python, "", "-c", check); err != nil {
		return "", fmt.Errorf("checking the installed image-processing tools: %w", err)
	}
	return python, os.WriteFile(marker, nil, 0644)
}
