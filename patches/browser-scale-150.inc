.equ browser_width, 1434
.equ browser_height, 900
.equ browser_width_bits, 0x44b34000
.equ browser_height_bits, 0x44610000
.equ browser_zoom_bits, 0x3fc00000
.equ browser_scrollbar_marker, 8

# Round a signed logical pixel position back to screen pixels after the
# stock converter has truncated the input towards zero.
.macro project_browser_pixel
    lea eax, [eax+eax*2]
    mov edx, eax
    not edx
    shr edx, 31
    add eax, edx
    sar eax, 1
.endm
