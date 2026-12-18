# The Sims 3 UI HD Setup

## Install

Close the game and launcher, then open `Sims3UIHD-Setup.exe`. Setup detects the Steam game and Documents folders. Review the paths and components under **Advanced options**, then select **Install**.

## Choose components and graphics API

Under **Interface**, use **Enable HD interface** and **Interface scale** to choose the size of menus, text and controls. Both scales use the same HD artwork and texture cache. **Upscale thumbnails (×2)** is independent of the interface. See the [component overview](../README.md#what-it-does) for the other options.

Under **Game fixes**, **Game performance optimizations** enables the routing improvements and **Fix dark fullscreen captures** corrects capture brightness in fullscreen mode. Setup enables both by default.

**Graphics API** defaults to Direct3D 9. Choose **Direct3D 12 (D3D9On12)** to use the experimental Windows translation layer or **Vulkan (DXVK, downloads from GitHub)** to use the latest stable DXVK release. DXVK requires a compatible [Vulkan driver](https://github.com/doitsujin/dxvk/wiki/Driver-support). Move any manually installed `d3d9.dll` out of `Game/Bin` before selecting Direct3D 12 or DXVK. Setup removes its own DXVK DLL when you switch APIs or use **Remove mod**.

## Configure or remove the mod

Close the game and launcher and reopen Setup. Select **Configure**, edit the components, then select **Apply changes**. Changing the interface scale alone works offline with an intact installation. **More actions → Remove mod** restores the saved originals and keeps cached textures and other mods. Setup keeps original copies of the game files it replaces, so enabling the interface can require additional disk space.

## Reuse a texture cache

Setup uses `Sims3UIHDCache` beside the installer by default. To reuse an existing cache, select its folder under **Advanced options → Texture cache**.

A complete texture cache lets Setup install without downloading Python, the model or textures. If model-generated textures are missing, Setup downloads portable Python, its dependencies and IllustrationJaNai as needed. Generating those textures requires a CUDA-capable NVIDIA GPU. Setup needs internet access to install DXVK even if the texture cache is complete.

Use **More actions → Export cache** to save the selected texture cache to a new ZIP file. You can also select **Export cache** on the completion screen. To reuse an archive, select the destination cache under **Advanced options → Texture cache** and choose **More actions → Import cache**. The ZIP contains texture files only. Import fills missing entries and keeps existing files.

## Switch from a manual installation

If you previously installed UI HD by hand, remove those UI HD packages before using Setup and use Steam's file verification to restore modified game archives and the original executable.

See the [development guide](../docs/development.md#build-setup-on-windows) to build Setup from source.
