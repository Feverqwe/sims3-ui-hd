# The Sims 3 UI HD Setup

## Install

Close the game and launcher, then open `Sims3UIHD-Setup.exe`. Setup detects the Steam game and Documents folders. Review the paths and components under **Advanced options**, then select **Install**.

## Choose components

Use **Interface scale** to set the size of menus, text and controls. Either scale uses the same HD artwork and texture cache. The thumbnail upgrade, high-resolution memory fix, No Store, offline mode, intro skipping, 120 FPS cap, and random loading themes and tips can be enabled independently.

Under **Advanced options → Game fixes**, use **Game performance optimizations** to control the combined routing fixes.

**Fix dark fullscreen captures** is enabled by default to correct the brightness of screenshots and recordings in fullscreen mode.

**Graphics API** defaults to Direct3D 9. Choose **Direct3D 12 (D3D9On12)** to use the experimental Windows translation layer or choose **Vulkan (DXVK)** to download the latest stable DXVK release from GitHub. DXVK requires a compatible [Vulkan driver](https://github.com/doitsujin/dxvk/wiki/Driver-support). Move any manually installed `d3d9.dll` out of `Game/Bin` before selecting Direct3D 12 or DXVK. Setup removes its own DXVK DLL when you switch APIs or use **Remove mod**.

## Configure or remove the mod

Close the game and launcher and reopen Setup. Select **Configure** to change components. Changing the interface scale alone works offline with an intact installation. **More actions → Remove mod** restores the saved originals and keeps cached textures and other mods. Setup keeps original copies of the game files it replaces, so enabling the interface can require additional disk space.

## Reuse a texture cache

Setup uses `Sims3UIHDCache` beside the installer by default. To reuse an existing cache, select its folder under **Advanced options → Texture cache**.

A complete texture cache lets Setup install without downloading Python, the model or textures. If model-generated textures are missing, Setup downloads portable Python, its dependencies and IllustrationJaNai as needed. Generating those textures requires a CUDA-capable NVIDIA GPU. Selecting DXVK for a fresh installation also requires a connection.

Use **More actions → Export cache** to save a ZIP of the selected texture cache. Use **More actions → Import cache** to fill missing entries in another cache from that ZIP. The archive contains only texture files. Import keeps existing cache entries.

## Switch from a manual installation

If you previously installed UI HD by hand, remove those UI HD packages before using Setup and use Steam's file verification to restore modified game archives and the original executable.

See the [development guide](../docs/development.md#build-setup-on-windows) to build Setup from source.
