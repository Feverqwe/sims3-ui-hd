.intel_syntax noprefix
.code32
.text
.globl ui_geometry_scale

# Five-byte jumps in the same order as the redirected entries in Go.
jmp measure_checkbox
jmp measure_hud_button
jmp measure_sheet_frame
jmp measure_standard_slider
jmp project_preferred_size
jmp scaled_project_preferred
jmp project_layout_size
jmp dialog_slice_scale
jmp button_slice_scale
jmp scale_scrollbar_measurement_150
jmp scrollbar_sprite_density
jmp scale_scrollbar_minimum_150
jmp scale_scrollbar_offset_150
jmp align_scrollbar_hit_150
jmp std_fallback_frame_150
jmp interpolate_scroll_arrow_150
jmp repeat_animation_table_arrow_150
jmp browser_page_zoom_150
jmp browser_scrollbar_view_150
jmp legacy_slider_atlas_150
jmp compact_mask_mode
jmp compact_mask_bounds_height
jmp compact_mask_bounds_width
jmp compact_mask_point_x
jmp compact_mask_point_y
jmp compact_mask_frame_mode
jmp compact_mask_glow_mode
jmp project_scrollbar_mask_150

.p2align 4
ui_geometry_scale:
    .float 1.5, 1.5, 1.5, 1.5
