package setup

import (
	"context"
	"crypto/sha256"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"time"
)

const (
	modelArchive = "IllustrationJaNai_V3detail.zip"
	modelURL     = "https://github.com/the-database/MangaJaNai/releases/download/3.0.0/" + modelArchive
	modelSHA     = "27749962bc934779f867730cdb10617e3d7475313f920a7a966c56b75dbdbeda"
)

func prepareModel(ctx context.Context, cache string, report func(event)) (string, error) {
	root, err := resolvedDirectory(cache, true)
	if err != nil {
		return "", err
	}
	destination, err := within(root, "SetupDependencies/"+modelArchive)
	if err != nil {
		return "", err
	}
	report(event{Type: "step", Text: "Checking the cached upscale model"})
	return destination, cacheDownload(ctx, destination, modelURL, modelSHA, 350<<20, func() {
		report(event{Type: "step", Text: "Downloading the IllustrationJaNai upscale model"})
	})
}

func cacheDownload(ctx context.Context, target, url, digest string, limit int64, downloading func()) error {
	sum, err := optionalChecksum(target)
	if err != nil {
		return err
	}
	if sum == digest {
		return nil
	}

	req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		return err
	}
	downloading()
	client := http.Client{Timeout: time.Hour}
	response, err := client.Do(req)
	if err != nil {
		return err
	}
	defer response.Body.Close()
	if response.StatusCode != http.StatusOK {
		return fmt.Errorf("downloading %s returned %s", filepath.Base(target), response.Status)
	}
	if response.ContentLength > limit {
		return fmt.Errorf("downloading %s exceeds %d bytes", filepath.Base(target), limit)
	}
	if err := os.MkdirAll(filepath.Dir(target), 0755); err != nil {
		return err
	}
	file, err := os.CreateTemp(filepath.Dir(target), ".download-*.tmp")
	if err != nil {
		return err
	}
	defer os.Remove(file.Name())
	defer file.Close()

	hash := sha256.New()
	writer := io.MultiWriter(file, hash)
	count, err := io.Copy(writer, io.LimitReader(response.Body, limit+1))
	if err != nil {
		return err
	}
	if count > limit || fmt.Sprintf("%x", hash.Sum(nil)) != digest {
		return fmt.Errorf("the downloaded %s failed integrity verification", filepath.Base(target))
	}
	if err := file.Sync(); err != nil {
		return err
	}
	if err := file.Close(); err != nil {
		return err
	}
	return os.Rename(file.Name(), target)
}
