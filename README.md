# The Sims 3 UI HD

A larger, sharper interface for playing The Sims 3 at 1080p and higher. Choose an interface scale and use HD artwork and thumbnails.

[Download from GitHub Releases](https://github.com/Feverqwe/sims3-ui-hd/releases) · [Join the Discord](https://discord.gg/PHmyWuBHj)

![The Sims 3 at 4K in Live Mode with the enlarged UI HD control panel](docs/sims3-ui-hd-4k.jpg)

## What it does

- **Adjustable interface scale.** Enlarges menus, panels, text and controls. Both scales use the same HD artwork for icons, buttons and frames.
- **×2 thumbnails.** Sharpens Sim portraits, catalog thumbnails and newly generated household and lot previews. Existing saves and their previews still work.
- **4K memory fix.** Addresses a PNG decoding leak that can cause missing textures and crashes. It also keeps incomplete Store thumbnails out of the cache.
- **Optional tweaks.** Hide in-game Store offers, use offline mode, skip the intro movies, cap the game at 120 FPS or randomize the startup loading screen and tips.
- **Graphics API.** Use Direct3D 9, experimental Direct3D 12 via D3D9On12, or Vulkan via DXVK.

## Compatibility

**The Sims 3 for Windows on Steam, version 1.67.2.024037.** Works with the base game and any combination of Steam expansion and stuff packs.

## Install

1. Download `Sims3UIHD-Setup.exe` and close the game and launcher.
2. Open Setup and confirm the detected Steam installation. Under **Advanced options**, choose ×1.5 for 1920×1080 or higher, or ×2 for 2560×1440 or higher. The interface and thumbnail upgrades can be enabled independently.
3. Select **Install**, then start the game through Steam.

Generating missing HD textures requires an internet connection for the initial downloads and a CUDA-capable NVIDIA GPU. With a complete texture cache, Setup can install offline unless you select DXVK, which checks GitHub for the latest stable release. See the [Setup guide](installer/README.md) for cache import, configuration and removal.

## Development

See the [development guide](docs/development.md) for source builds, standalone components and release instructions.

This project is not endorsed by or affiliated with EA or its licensors.
