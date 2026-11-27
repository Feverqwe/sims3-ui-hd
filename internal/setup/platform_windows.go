package setup

import (
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
	"syscall"
	"unsafe"
)

const steamApp = "47890"

func publishTextureArchive(staged, destination string) error {
	from, err := syscall.UTF16PtrFromString(staged)
	if err != nil {
		return err
	}
	to, err := syscall.UTF16PtrFromString(destination)
	if err != nil {
		return err
	}
	return syscall.MoveFile(from, to)
}

func verifyNativeImage(path string) error {
	file, err := os.Open(path)
	if err != nil {
		return err
	}
	defer file.Close()
	const secImage = 0x01000000
	image, err := syscall.CreateFileMapping(syscall.Handle(file.Fd()), nil, syscall.PAGE_READONLY|secImage, 0, 0, nil)
	if err != nil {
		return fmt.Errorf("Windows rejected the staged TS3W.exe: %w", err)
	}
	return syscall.CloseHandle(image)
}

var (
	libraryPath   = regexp.MustCompile(`(?mi)^\s*"path"\s*"([^"]+)"`)
	gameDirectory = regexp.MustCompile(`(?mi)^\s*"installdir"\s*"([^"]+)"`)
)

func findGame() string {
	roots := []string{}
	registry := exec.Command("reg.exe", "query", `HKCU\Software\Valve\Steam`, "/v", "SteamPath")
	registry.SysProcAttr = &syscall.SysProcAttr{HideWindow: true}
	if output, err := registry.Output(); err == nil {
		if _, value, ok := strings.Cut(string(output), "REG_SZ"); ok {
			roots = append(roots, strings.TrimSpace(value))
		}
	}
	if programFiles := os.Getenv("ProgramFiles(x86)"); programFiles != "" {
		roots = append(roots, filepath.Join(programFiles, "Steam"))
	}
	for _, root := range roots {
		libraries := []string{root}
		data, _ := os.ReadFile(filepath.Join(root, "steamapps", "libraryfolders.vdf"))
		for _, entry := range libraryPath.FindAllStringSubmatch(string(data), -1) {
			libraries = append(libraries, strings.ReplaceAll(entry[1], `\\`, `\`))
		}
		for _, library := range libraries {
			steamapps := filepath.Join(library, "steamapps")
			info, _ := os.ReadFile(filepath.Join(steamapps, "appmanifest_"+steamApp+".acf"))
			dir := gameDirectory.FindStringSubmatch(string(info))
			if len(dir) > 1 && filepath.IsLocal(dir[1]) {
				candidate := filepath.Join(steamapps, "common", dir[1])
				if gameVersion(candidate) == nil {
					return candidate
				}
			}
		}
	}
	return ""
}

func findProfile() string {
	var folder [260]uint16
	const personal = 0x0005
	proc := syscall.NewLazyDLL("shell32.dll").NewProc("SHGetFolderPathW")
	result, _, _ := proc.Call(0, personal, 0, 0, uintptr(unsafe.Pointer(&folder[0])))
	if result != 0 {
		return ""
	}
	return filepath.Join(syscall.UTF16ToString(folder[:]), "Electronic Arts", "The Sims 3")
}

func gameClosed() error {
	handle, err := syscall.CreateToolhelp32Snapshot(syscall.TH32CS_SNAPPROCESS, 0)
	if err != nil {
		return err
	}
	defer syscall.CloseHandle(handle)
	var process syscall.ProcessEntry32
	process.Size = uint32(unsafe.Sizeof(process))
	for err = syscall.Process32First(handle, &process); err == nil; err = syscall.Process32Next(handle, &process) {
		name := strings.ToLower(syscall.UTF16ToString(process.ExeFile[:]))
		switch name {
		case "ts3.exe", "ts3w.exe", "sims3launcher.exe", "sims3launcherw.exe":
			return fmt.Errorf("close The Sims 3 and its launcher before installing (%s)", name)
		}
	}
	if !errors.Is(err, syscall.ERROR_NO_MORE_FILES) {
		return err
	}
	return nil
}

func lockSetup() (func(), error) {
	name, _ := syscall.UTF16PtrFromString(`Local\TheSims3UIHDSetup`)
	proc := syscall.NewLazyDLL("kernel32.dll").NewProc("CreateMutexW")
	handle, _, err := proc.Call(0, 0, uintptr(unsafe.Pointer(name)))
	if handle == 0 {
		return nil, err
	}
	close := func() { syscall.CloseHandle(syscall.Handle(handle)) }
	if errors.Is(err, syscall.ERROR_ALREADY_EXISTS) {
		close()
		return nil, errors.New("another Sims 3 UI HD installation is running")
	}
	return close, nil
}
