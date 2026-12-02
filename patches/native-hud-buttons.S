.intel_syntax noprefix
.code32
.text
.ifdef UI_SCALE_150
    .include "ui-geometry-scale.inc"
.endif
.globl measure_hud_button
# Apply the authored 2x scale to fixed-axis standard pushbutton measurements.
# The existing checkbox hook still handles every button afterwards.
measure_hud_button:
    test al, al
    jz previous
    cmp DWORD PTR [esi+0x258], 1
    jne previous
    cmp DWORD PTR [esi+0x25c], 6
    jne previous
    push ecx
    mov ecx, [esi+0x204]
    cmp DWORD PTR [ecx], 0xfbf7e0
    jne skip
    cmp DWORD PTR [ecx+0x54], 1
    je check_scale
    cmp DWORD PTR [ecx+0x54], 4
    jne skip
check_scale:
    .ifdef UI_SCALE_150
        cmp DWORD PTR [ecx+0x68], ui_scale_bits
    .else
        cmp DWORD PTR [ecx+0x68], 0x40000000
    .endif
    jne skip
    .ifdef UI_SCALE_150
        cmp DWORD PTR [ecx+0x6c], ui_scale_bits
    .else
        cmp DWORD PTR [ecx+0x6c], 0x40000000
    .endif
    jne skip
    pop ecx
    movq xmm0, [esp+0x10]
    .ifdef UI_SCALE_150
        mulps xmm0, XMMWORD PTR [ui_geometry_scale]
    .else
        addps xmm0, xmm0
    .endif
    movq [esp+0x10], xmm0
    jmp previous
skip:
    pop ecx
previous:
    jmp 0xf94e10
