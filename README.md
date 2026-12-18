# The Sims 3 UI HD

A larger, sharper interface for The Sims 3 at 1080p and higher, with fixes for high-resolution texture loading and slow route searches.

[Download from GitHub Releases](https://github.com/Feverqwe/sims3-ui-hd/releases) · [Join the Discord](https://discord.gg/PHmyWuBHj)

![The Sims 3 at 4K in Live Mode with the enlarged UI HD control panel](docs/sims3-ui-hd-4k.jpg)

## What it does

| Component | What changes in the game |
| --- | --- |
| **Interface scale** | Makes menus, panels, text and controls larger while keeping the original layout and proportions. It also corrects tooltip spacing and the clickable areas of scaled controls. Choose ×1.5 at 1080p or higher, or ×2 at 1440p or higher. |
| **HD interface artwork** | Both interface scales use the same higher-resolution icons, buttons, frames and other artwork for the base game and installed packs. |
| **×2 thumbnails** | Doubles the resolution of Sim portraits, catalog thumbnails and newly generated household and lot previews. Existing saves and previews remain readable. The thumbnail upgrade can be enabled separately from the HD interface. |
| **High-resolution memory fix** | Fixes a PNG decoding leak that can cause missing textures and crashes. Incomplete Store thumbnail downloads stay out of the cache. |
| **Game performance optimizations** | Speeds up selected local, long-distance and water route searches. Also fixes repeated failed approaches at several Isla Paradiso ports. See [Routing improvements](#routing-improvements). |
| **No Store** | Hides in-game Store offers, notifications, purchase controls and the Sims 4 ad in the main menu. Installed worlds and items remain available. |
| **Offline mode** | Disables the game's connections to its online services. Steam manages its own connection. |
| **Skip intro movies** | Skips the opening videos and keeps the regular loading screen. |
| **120 FPS cap** | Limits the game to 120 frames per second. |
| **Random loading screen and tips** | Varies the loading theme and tips at startup. |
| **Fullscreen capture fix** | Corrects the brightness of screenshots and recordings taken in fullscreen mode. |
| **Graphics API** | Choose Direct3D 9 (default), experimental Direct3D 12 via D3D9On12, or Vulkan via DXVK. |

### Routing improvements

The optimizations can shorten simulation pauses when Sims plan routes around lots, across the world or on water. In Isla Paradiso they also help Sims reach several ports on foot or via stairs. The benefit varies by route and scene.

Setup enables the optimizations by default. You can toggle them under **Advanced options → Game fixes → Game performance optimizations**.

## Compatibility

**The Sims 3 for Windows on Steam, version 1.67.2.024037.** Works with the base game and any combination of Steam expansion and stuff packs.

## Install

1. Download `Sims3UIHD-Setup.exe` and close the game and launcher.
2. Open Setup and confirm the detected Steam installation. Use **Advanced options** to choose an interface scale and review the components.
3. Select **Install**, then start the game through Steam.

Setup needs a CUDA-capable NVIDIA GPU to generate missing HD textures and an internet connection for the initial downloads. With a complete texture cache, you can install offline using Direct3D 9 or Direct3D 12. Installing DXVK requires internet access.

Reopen Setup and choose **Configure** to change components, then select **Apply changes**. Use **More actions → Remove mod** to restore the original game files and keep the texture cache and other mods. See the [Setup guide](installer/README.md) for cache import, configuration and removal.

## Development

See the [development guide](docs/development.md) for source builds, standalone components and release instructions.

This project is not endorsed by or affiliated with EA or its licensors.
