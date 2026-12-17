package setup

import (
	"encoding/json"
	"flag"
	"fmt"
	"strconv"
	"strings"
)

const (
	modFolder                = "Sims3UIHD"
	managedPackagePath       = "Overrides/TS3-UI-HD-Managed.package"
	legacyManagedPackagePath = "Overrides/TS3-No-Store-Native-Managed.package"
	// ManagedModListPath is the Setup script override's path relative to Mods.
	ManagedModListPath = modFolder + "/" + managedPackagePath
)

type components struct {
	UI              bool   `json:"ui"`
	UIScale         string `json:"ui-scale,omitempty"`
	Thumbnails      bool   `json:"thumbnails"`
	Fix4K           bool   `json:"fix-4k"`
	FullscreenGamma bool   `json:"fix-fullscreen-gamma"`
	Performance     bool   `json:"fix-performance"`
	D3D9On12        bool   `json:"d3d9on12"`
	DXVK            bool   `json:"dxvk,omitempty"`
	NoStore         bool   `json:"no-store"`
	Offline         bool   `json:"offline"`
	Intro           bool   `json:"skip-intro"`
	FPS             bool   `json:"frame-cap"`
	Loading         bool   `json:"random-loading"`
}

var defaultComponents = components{UI: true, Thumbnails: true, Fix4K: true, FullscreenGamma: true, Performance: true, Intro: true, FPS: true, Loading: true}

func (c *components) UnmarshalJSON(data []byte) error {
	type options components
	var decoded struct {
		options
		Thumbnails *bool `json:"thumbnails"`
	}
	// Older installers applied the performance fixes without a separate setting.
	decoded.Performance = defaultComponents.Performance
	decoded.FullscreenGamma = defaultComponents.FullscreenGamma
	if err := json.Unmarshal(data, &decoded); err != nil {
		return err
	}
	*c = components(decoded.options)
	// Receipts written before the split used UI for both options.
	c.Thumbnails = c.UI
	if decoded.Thumbnails != nil {
		c.Thumbnails = *decoded.Thumbnails
	}
	return c.normalizeUIScale()
}

func (c *components) flags(flags *flag.FlagSet) {
	flags.BoolVar(&c.UI, "ui", c.UI, "scale the interface")
	flags.StringVar(&c.UIScale, "ui-scale", c.UIScale, "interface scale (1.5 or 2)")
	flags.BoolVar(&c.Thumbnails, "thumbnails", c.Thumbnails, "double thumbnails")
	flags.BoolVar(&c.Fix4K, "fix-4k", c.Fix4K, "fix PNG decoding leaks and reject incomplete Store thumbnails")
	flags.BoolVar(&c.FullscreenGamma, "fix-fullscreen-gamma", c.FullscreenGamma, "correct gamma in fullscreen captures")
	flags.BoolVar(&c.Performance, "fix-performance", c.Performance, "apply the combined native performance fixes")
	flags.BoolVar(&c.D3D9On12, "d3d9on12", c.D3D9On12, "use the Windows Direct3D 9 on Direct3D 12 runtime")
	flags.BoolVar(&c.DXVK, "dxvk", c.DXVK, "install the latest stable DXVK release")
	flags.BoolVar(&c.NoStore, "no-store", c.NoStore, "disable the in-game Store")
	flags.BoolVar(&c.Offline, "offline", c.Offline, "disable the game's WinINet sessions")
	flags.BoolVar(&c.Intro, "skip-intro", c.Intro, "skip intro movies")
	flags.BoolVar(&c.FPS, "frame-cap", c.FPS, "limit the game to 120 FPS")
	flags.BoolVar(&c.Loading, "random-loading", c.Loading, "randomize loading themes and tips")
}

func (c *components) normalizeUIScale() error {
	switch c.UIScale {
	case "", "2":
		c.UIScale = ""
	case "1.5":
		if !c.UI {
			c.UIScale = ""
		}
	default:
		return fmt.Errorf("unsupported interface scale %q", c.UIScale)
	}
	return nil
}

func (c components) interfaceScale() string {
	if c.UI && c.UIScale != "" {
		return c.UIScale
	}
	return "2"
}

func (c components) nativeArgs() []string {
	value := strconv.FormatBool
	return []string{"-ui=" + value(c.UI), "-ui-scale=" + c.interfaceScale(), "-thumbnails=" + value(c.Thumbnails), "-fix-4k=" + value(c.Fix4K), "-offline=" + value(c.Offline),
		"-skip-intro=" + value(c.Intro), "-frame-cap=" + value(c.FPS), "-random-loading=" + value(c.Loading),
		"-d3d9on12=" + value(c.D3D9On12), "-fix-performance=" + value(c.Performance), "-fix-fullscreen-gamma=" + value(c.FullscreenGamma)}
}

type setupSettings struct {
	Options components        `json:"options"`
	Choices map[string]string `json:"choices"`
}

func (c components) settings() *setupSettings {
	renderer := "d3d9"
	switch {
	case c.D3D9On12:
		renderer = "d3d12"
	case c.DXVK:
		renderer = "dxvk"
	}
	return &setupSettings{Options: c, Choices: map[string]string{"renderer": renderer, "ui-scale": c.interfaceScale()}}
}

func (c *components) selectRenderer(value string) error {
	switch value {
	case "":
		if !c.D3D9On12 || !c.DXVK {
			return nil
		}
	case "d3d9", "d3d12", "dxvk":
		c.D3D9On12, c.DXVK = value == "d3d12", value == "dxvk"
		return nil
	default:
		return fmt.Errorf("unknown renderer %q", value)
	}
	return fmt.Errorf("choose either Direct3D 12 or DXVK")
}

func (c components) flagValues() []string {
	return append(c.nativeArgs(), "-no-store="+strconv.FormatBool(c.NoStore), "-dxvk="+strconv.FormatBool(c.DXVK))
}

func applyUnspecifiedOptions(flags *flag.FlagSet, baseline components) error {
	passed := make(map[string]bool)
	flags.Visit(func(value *flag.Flag) { passed[value.Name] = true })
	for _, value := range baseline.flagValues() {
		name, setting, _ := strings.Cut(strings.TrimPrefix(value, "-"), "=")
		if !passed[name] {
			if err := flags.Set(name, setting); err != nil {
				return err
			}
		}
	}
	return nil
}
