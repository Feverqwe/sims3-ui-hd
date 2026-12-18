package setup

import (
	"bytes"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strings"
)

const (
	stateFolder = ".sims3uihd"
	stateFile   = stateFolder + "/installation.json"
	gameEXE     = "Game/Bin/TS3W.exe"
)

type installation struct {
	Profile        string     `json:"profile"`
	Options        components `json:"options"`
	Files          manifest   `json:"files"`
	OriginalConfig string     `json:"original_config_sha256,omitempty"`
	Roles          string     `json:"dlc_roles,omitempty"`
}

type installedFile struct {
	path string
	game bool
	file artifact
}

func installFiles(files manifest) (map[string]installedFile, error) {
	index := make(map[string]installedFile)
	add := func(isGame bool, name string, row artifact) error {
		key := strings.ToLower(name)
		if _, err := localPath(name); err != nil {
			return err
		}
		if _, duplicate := index[key]; duplicate || !validHash(row.SHA) || isGame && !validHash(row.Original) {
			return fmt.Errorf("invalid or duplicate installation entry %s", name)
		}
		index[key] = installedFile{name, isGame, row}
		return nil
	}
	if files.Exe.SHA != "" {
		if err := add(true, gameEXE, files.Exe); err != nil {
			return nil, err
		}
	}
	for _, row := range files.Archives {
		if _, valid := archiveProduct(row.Path); !valid {
			return nil, fmt.Errorf("invalid contextual archive %q", row.Path)
		}
		if err := add(true, row.Path, row); err != nil {
			return nil, err
		}
	}
	for _, row := range files.Packages {
		if !strings.EqualFold(filepath.Ext(row.Path), ".package") || row.Priority < 0 || row.Priority > 65535 {
			return nil, fmt.Errorf("invalid mod package %q", row.Path)
		}
		if err := add(false, "Mods/"+modFolder+"/"+row.Path, row); err != nil {
			return nil, err
		}
	}
	return index, nil
}

func loadInstallation(game, profile, stockExe string) (installation, string, error) {
	name, err := within(game, stateFile)
	if err != nil {
		return installation{}, "", err
	}
	data, err := os.ReadFile(name)
	if errors.Is(err, os.ErrNotExist) {
		return installation{}, "", nil
	}
	if err != nil {
		return installation{}, "", err
	}
	var state installation
	if err := json.Unmarshal(data, &state); err != nil {
		return installation{}, "", err
	}
	if !strings.EqualFold(filepath.Clean(profile), filepath.Clean(state.Profile)) {
		return installation{}, "", fmt.Errorf("this installation belongs to the Documents folder %s", state.Profile)
	}
	if state.Files.Exe.SHA != "" && state.Files.Exe.Original != stockExe {
		return installation{}, "", errors.New("the saved original executable does not match this Steam version")
	}
	if wrapper := state.Files.DXVK; state.Options.DXVK != (wrapper != nil) ||
		wrapper != nil && (!validHash(wrapper.SHA) || state.Options.D3D9On12) {
		return installation{}, "", errors.New("the saved DXVK installation record is invalid")
	}
	if water := state.Files.WaterRoute; water != nil &&
		(!state.Options.Performance || !validHash(water.SHA) || water.Original != "") {
		return installation{}, "", errors.New("the saved water route library record is invalid")
	}
	if routing := state.Files.RegionalRoute; routing != nil &&
		(state.Files.WaterRoute == nil || !validHash(routing.Admission.SHA) || routing.Admission.Original != "" ||
			routing.Gather != nil && (!validHash(routing.Gather.SHA) || routing.Gather.Original != "")) {
		return installation{}, "", errors.New("the saved regional routing library record is invalid")
	}
	if _, err := installFiles(state.Files); err != nil {
		return installation{}, "", err
	}
	return state, dataDigest(data), nil
}

func dataDigest(data []byte) string { return fmt.Sprintf("%x", sha256.Sum256(data)) }

func originalPath(game, relative string) (string, error) {
	return within(game, stateFolder+"/originals/"+relative)
}

func originalExecutable(game, original string, prior installation) (string, error) {
	path, err := within(game, gameEXE)
	if err != nil {
		return "", err
	}
	sum, err := checksum(path)
	if err != nil {
		return "", err
	}
	if sum == original && prior.Files.Exe.SHA == "" {
		return path, nil
	}
	if sum != prior.Files.Exe.SHA {
		return "", errors.New("TS3W.exe differs from the recorded executable. Verify the game files in Steam")
	}
	path, err = originalPath(game, gameEXE)
	if err != nil {
		return "", err
	}
	sum, err = checksum(path)
	if err != nil || sum != original {
		return "", errors.New("the saved original TS3W.exe is missing or damaged")
	}
	return path, nil
}

func sameFile(path, sum string) error {
	actual, err := optionalChecksum(path)
	if err != nil {
		return err
	}
	if actual != sum {
		return fmt.Errorf("%s differs from the recorded file", path)
	}
	return nil
}

// Keep only installer-owned entries inside Resource.cfg. The original hash
// distinguishes an inserted separator from a later edit made by the player.
func updateConfig(data []byte, prior, next []artifact, original string) ([]byte, error) {
	existing := data
	var priorBlock []byte
	if len(prior) != 0 {
		block, err := mergeConfig(nil, append([]artifact(nil), prior...))
		if err != nil {
			return nil, err
		}
		at := bytes.Index(data, block)
		if at < 0 || bytes.Count(data, []byte(configStart)) != 1 || bytes.Count(data, []byte(configEnd)) != 1 {
			return nil, errors.New("Resource.cfg no longer contains the recorded Sims 3 UI HD entries")
		}
		priorBlock = block
		data = append(bytes.Clone(data[:at]), data[at+len(block):]...)
		if trimmed := bytes.TrimSuffix(data, []byte("\r\n")); dataDigest(trimmed) == original {
			data = trimmed
		}
	}
	if len(next) == 0 {
		return data, nil
	}
	if bytes.Contains(data, []byte(configStart)) || bytes.Contains(data, []byte(configEnd)) {
		return nil, errors.New("Resource.cfg already contains a Sims 3 UI HD installation without a receipt")
	}
	revised, err := mergeConfig(data, append([]artifact(nil), next...))
	if err == nil && len(priorBlock) != 0 && bytes.HasSuffix(revised, priorBlock) {
		// Keep the same entries in their original position among the user's rules.
		return existing, nil
	}
	return revised, err
}

func reconcile(game, profile, build, priorHash string, prior, next installation, remove bool) (plan, []string, error) {
	old, err := installFiles(prior.Files)
	if err != nil {
		return plan{}, nil, err
	}
	desired, err := installFiles(next.Files)
	if err != nil {
		return plan{}, nil, err
	}
	var result plan
	var obsoleteBackups []string
	wrapper, err := planDXVK(game, build, prior.Files.DXVK, next.Files.DXVK)
	if err != nil {
		return plan{}, nil, err
	}
	if wrapper.target != "" {
		result.transfers = append(result.transfers, wrapper)
	}
	routing, err := planRoutingLibraries(game, build, prior.Files, next.Files)
	if err != nil {
		return plan{}, nil, err
	}
	result.transfers = append(result.transfers, routing...)
	for _, key := range slices.Sorted(maps.Keys(desired)) {
		row := desired[key]
		before, owned := old[key]
		if owned && before.file.SHA == row.file.SHA {
			continue
		}
		root := profile
		if row.game {
			root = game
		}
		target, err := within(root, row.path)
		if err != nil {
			return plan{}, nil, err
		}
		source, err := within(build, row.file.Source)
		if err != nil {
			return plan{}, nil, err
		}
		item := transfer{source: source, target: target, sha: row.file.SHA}
		if owned {
			item.expected = before.file.SHA
		} else if row.game {
			item.expected = row.file.Original
			item.preserve, err = originalPath(game, row.path)
			if err != nil {
				return plan{}, nil, err
			}
			if _, err := os.Lstat(item.preserve); !errors.Is(err, os.ErrNotExist) {
				return plan{}, nil, fmt.Errorf("a saved original already exists for %s", row.path)
			}
		}
		if err := sameFile(target, item.expected); err != nil {
			return plan{}, nil, err
		}
		result.transfers = append(result.transfers, item)
	}
	for _, key := range slices.Sorted(maps.Keys(old)) {
		row := old[key]
		if _, remains := desired[key]; remains {
			continue
		}
		root := profile
		if row.game {
			root = game
		}
		target, err := within(root, row.path)
		if err != nil {
			return plan{}, nil, err
		}
		sum, err := optionalChecksum(target)
		if err != nil {
			return plan{}, nil, err
		}
		if !row.game && sum == "" {
			continue
		}
		item := transfer{target: target, expected: row.file.SHA}
		if row.game {
			backup, err := originalPath(game, row.path)
			if err != nil {
				return plan{}, nil, err
			}
			item.source, item.sha, item.restore = backup, row.file.Original, true
			obsoleteBackups = append(obsoleteBackups, backup)
			if sum == item.sha {
				continue
			}
			if product, _ := archiveProduct(row.path); product != "" && sum == "" && !installedProduct(game, product) {
				continue
			}
		}
		if sum != item.expected {
			return plan{}, nil, fmt.Errorf("%s changed outside Setup", row.path)
		}
		result.transfers = append(result.transfers, item)
	}

	if len(prior.Files.Packages)+len(next.Files.Packages) != 0 {
		cfg, err := within(profile, "Mods/Resource.cfg")
		if err != nil {
			return plan{}, nil, err
		}
		data, err := os.ReadFile(cfg)
		if err != nil && !errors.Is(err, os.ErrNotExist) {
			return plan{}, nil, err
		}
		expected := ""
		if err == nil {
			expected = dataDigest(data)
		}
		if len(prior.Files.Packages) == 0 {
			next.OriginalConfig = expected
		}
		revised, err := updateConfig(data, prior.Files.Packages, next.Files.Packages, next.OriginalConfig)
		if err != nil {
			return plan{}, nil, err
		}
		if !bytes.Equal(data, revised) {
			item := transfer{target: cfg, expected: expected, data: revised, sha: dataDigest(revised)}
			if len(revised) == 0 && next.OriginalConfig == "" {
				item.sha = ""
			}
			result.transfers = append(result.transfers, item)
		}
	}
	state, err := within(game, stateFile)
	if err != nil {
		return plan{}, nil, err
	}
	receipt := transfer{target: state, expected: priorHash}
	if !remove {
		for _, rows := range [][]artifact{next.Files.Packages, next.Files.Archives} {
			for i := range rows {
				rows[i].Source = ""
			}
		}
		next.Files.Exe.Source = ""
		if next.Files.DXVK != nil {
			next.Files.DXVK = &artifact{SHA: next.Files.DXVK.SHA}
		}
		if next.Files.WaterRoute != nil {
			next.Files.WaterRoute = &artifact{SHA: next.Files.WaterRoute.SHA}
		}
		if routing := next.Files.RegionalRoute; routing != nil {
			next.Files.RegionalRoute = &regionalRouteArtifacts{Admission: artifact{SHA: routing.Admission.SHA}}
			if routing.Gather != nil {
				next.Files.RegionalRoute.Gather = &artifact{SHA: routing.Gather.SHA}
			}
		}
		data, err := json.Marshal(next)
		if err != nil {
			return plan{}, nil, err
		}
		receipt.sha, receipt.data = dataDigest(data), data
	}
	if receipt.sha != receipt.expected {
		result.transfers = append(result.transfers, receipt)
	}
	return result, obsoleteBackups, nil
}
