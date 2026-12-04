# The Sims 3 UI HD Setup

The portable Windows Setup uses `Sims3UIHDCache` beside `Sims3UIHD-Setup.exe` by default. Select another **Texture cache** folder to reuse an existing one.

Close the game and launcher, then click **Install**. Setup detects the Steam game and Documents folders. Use **Advanced options** to change the paths or select components. Setup builds the mod from the selected Steam installation and detects which add-ons are installed. With a complete texture cache, Setup builds offline without Python or the model. Preparing missing model textures downloads portable Python, its image-processing dependencies, and IllustrationJaNai. Generating those textures requires a CUDA-capable NVIDIA GPU.

Use **Interface scale** to set the size of menus, text and controls. Either scale uses the same HD artwork and texture cache. The thumbnail upgrade, high-resolution memory fix, No Store, offline mode, intro skipping, 120 FPS cap, and random loading themes and tips can be enabled independently.

**Graphics API** defaults to Direct3D 9. Choose **Direct3D 12 (D3D9On12)** to use the experimental Windows translation layer or choose **Vulkan (DXVK)** to download the latest stable DXVK release from GitHub. DXVK requires a compatible [Vulkan driver](https://github.com/doitsujin/dxvk/wiki/Driver-support). Move any manually installed `d3d9.dll` out of `Game/Bin` before selecting Direct3D 12 or DXVK. Setup removes its own DXVK DLL when you switch APIs or use **Remove mod**.

Reopen Setup and select **Configure** to change the components. Changing the interface scale alone works offline with an intact installation. **More actions → Remove mod** restores the saved originals and keeps cached textures and other mods. Setup keeps original copies of the game files it replaces, so enabling the interface can require additional disk space.

Under **Advanced options → Game fixes**, use **Game performance optimizations** to enable or disable the combined game optimizations.

Use **More actions → Export cache** to save a ZIP of the selected texture cache. Use **More actions → Import cache** to fill missing entries in another cache from that ZIP. The archive contains only texture files. Import keeps existing cache entries.

Setup preserves other entries in `Mods/Resource.cfg` and applies archive replacements only for installed products with matching stock files. If you previously installed UI HD by hand, remove those UI HD packages before using Setup and use Steam's file verification to restore modified game archives and the original executable.

See the [development guide](../docs/development.md#build-setup-on-windows) to build Setup from source.
