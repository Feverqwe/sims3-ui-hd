package setup

import (
	"archive/tar"
	"bytes"
	"compress/gzip"
	"context"
	"debug/pe"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"regexp"
	"strings"
	"time"
)

const (
	dxvkDLL       = "Game/Bin/d3d9.dll"
	dxvkGitHub    = "https://github.com/doitsujin/dxvk/releases/download/"
	dxvkLatestURL = "https://api.github.com/repos/doitsujin/dxvk/releases/latest"
)

var dxvkTag = regexp.MustCompile(`^v[0-9]+(\.[0-9]+)+$`)

func stageDXVK(ctx context.Context, cache, output string, report func(event)) (*artifact, error) {
	report(event{Type: "step", Text: "Checking GitHub for the latest DXVK release"})
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, dxvkLatestURL, nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("Accept", "application/vnd.github+json")
	client := http.Client{Timeout: 30 * time.Second}
	response, err := client.Do(req)
	if err != nil {
		return nil, err
	}
	defer response.Body.Close()
	if response.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("checking the latest DXVK release returned %s", response.Status)
	}
	var release struct {
		Tag        string `json:"tag_name"`
		Draft      bool   `json:"draft"`
		Prerelease bool   `json:"prerelease"`
		Assets     []struct {
			Name   string `json:"name"`
			URL    string `json:"browser_download_url"`
			Digest string `json:"digest"`
		} `json:"assets"`
	}
	if err := json.NewDecoder(io.LimitReader(response.Body, 1<<20)).Decode(&release); err != nil {
		return nil, err
	}
	if release.Draft || release.Prerelease || !dxvkTag.MatchString(release.Tag) {
		return nil, errors.New("GitHub did not return a stable DXVK release")
	}
	dir := "dxvk-" + strings.TrimPrefix(release.Tag, "v")
	name := dir + ".tar.gz"
	url := dxvkGitHub + release.Tag + "/" + name
	for _, asset := range release.Assets {
		digest := strings.TrimPrefix(asset.Digest, "sha256:")
		if asset.Name != name || asset.URL != url || digest == asset.Digest || !validHash(digest) {
			continue
		}
		archive, err := within(cache, "SetupDependencies/"+name)
		if err != nil {
			return nil, err
		}
		if err := cacheDownload(ctx, archive, url, digest, 64<<20, func() {
			report(event{Type: "step", Text: "Downloading DXVK " + release.Tag})
		}); err != nil {
			return nil, err
		}
		return extractDXVK(ctx, archive, dir+"/x32/d3d9.dll", output)
	}
	return nil, fmt.Errorf("DXVK %s has no verified Windows release archive", release.Tag)
}

func extractDXVK(ctx context.Context, archive, member, output string) (*artifact, error) {
	input, err := os.Open(archive)
	if err != nil {
		return nil, err
	}
	defer input.Close()
	stream, err := gzip.NewReader(input)
	if err != nil {
		return nil, err
	}
	defer stream.Close()
	files := tar.NewReader(io.LimitReader(contextReader{ctx, stream}, 256<<20))
	for {
		header, err := files.Next()
		if err == io.EOF {
			return nil, errors.New("the DXVK archive has no x32 d3d9.dll")
		}
		if err != nil {
			return nil, err
		}
		if strings.TrimPrefix(header.Name, "./") != member {
			continue
		}
		if header.Typeflag != tar.TypeReg || header.Size <= 0 || header.Size > 32<<20 {
			return nil, errors.New("the DXVK archive contains an invalid x32 d3d9.dll")
		}
		data, err := io.ReadAll(files)
		if err != nil {
			return nil, err
		}
		dll, err := pe.NewFile(bytes.NewReader(data))
		if err != nil {
			return nil, fmt.Errorf("reading the DXVK DLL: %w", err)
		}
		defer dll.Close()
		if dll.Machine != pe.IMAGE_FILE_MACHINE_I386 || dll.Characteristics&pe.IMAGE_FILE_DLL == 0 {
			return nil, errors.New("the DXVK archive does not contain a 32-bit DLL")
		}
		const source = "d3d9.dll"
		target, err := within(output, source)
		if err != nil {
			return nil, err
		}
		if err := os.WriteFile(target, data, 0644); err != nil {
			return nil, err
		}
		return &artifact{Source: source, SHA: dataDigest(data)}, nil
	}
}

func dxvkDestination(game string, owned *artifact) (string, string, error) {
	target, err := within(game, dxvkDLL)
	if err != nil {
		return "", "", err
	}
	sum, err := optionalChecksum(target)
	if err != nil {
		return "", "", err
	}
	if sum != "" && (owned == nil || owned.SHA != sum) {
		return "", "", fmt.Errorf("move the existing %s out of Game\\Bin before changing the graphics API", target)
	}
	return target, sum, nil
}

func planDXVK(game, build string, old, desired *artifact) (transfer, error) {
	if old == nil && desired == nil {
		return transfer{}, nil
	}
	target, expected, err := dxvkDestination(game, old)
	if err != nil {
		return transfer{}, err
	}
	if desired == nil && expected == "" || desired != nil && desired.SHA == expected {
		return transfer{}, nil
	}
	item := transfer{target: target, expected: expected}
	if desired != nil {
		item.source, err = within(build, desired.Source)
		item.sha = desired.SHA
	}
	return item, err
}
