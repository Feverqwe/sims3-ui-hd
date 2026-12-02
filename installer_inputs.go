package main

import "embed"

//go:embed installer/base-thumbnail-profile.json.gz installer/standalone-texture-profile.json.gz
//go:embed installer/artwork-texture-profile.json.gz
//go:embed installer/atlas-texture-profile.json.gz
//go:embed installer/hit-mask-profile.json.gz
//go:embed installer/layout-profile.zip
//go:embed installer/special-texture-profile.zip
//go:embed installer/UI.dll.bsdiff installer/GameplaySystems.dll.bsdiff
//go:embed installer/hd-store/*.bsdiff installer/stock-no-store/*.bsdiff
//go:embed installer/ui-scale-150/*/*.bsdiff
//go:embed preview/build_base_thumbnail_profile.py preview/build_context_thumbnail_archives.py preview/build_dlc_thumbnail_archives.py preview/build_shipped_thumbnail_art.py preview/dlc_ui_resource_roles.py preview/model_thumbnail_inventory.py preview/native_image_imports.py preview/report_json.py preview/scan_dlc_art.py
//go:embed preview/build_standalone_texture_profile.py
//go:embed preview/build_atlas_texture_profile.py
//go:embed preview/build_special_texture_profile.py
//go:embed ui-hd/alpha_weighted_resize.py ui-hd/atlas.py ui-hd/dbpf.py ui-hd/density_records.py ui-hd/edge_padding.py ui-hd/refpack.py ui-hd/resize.py ui-hd/upscale.py ui-hd/windows_model.py
//go:embed ui-hd/artwork_model.py
//go:embed ui-hd/hit_masks.py
var installerInputs embed.FS
