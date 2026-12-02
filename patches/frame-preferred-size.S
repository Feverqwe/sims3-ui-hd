.intel_syntax noprefix
.code32
.text
.ifdef UI_SCALE_150
    .include "ui-geometry-scale.inc"
.endif
.ifdef UI_SCALE_150
    .ifdef PROJECT_LAYOUT
        .set alternate_entry, 1
    .endif
.endif
.ifdef alternate_entry
    .globl scaled_project_preferred
.else
    .globl project_preferred_size
.endif

/* Flag for an explicitly doubled button layout. Scale the drawable
 * measurement before the original WinButton operation combines it with text.
 */
.ifdef alternate_entry
scaled_project_preferred:
.else
project_preferred_size:
.endif
    mov edx, DWORD PTR [esi + 0x25c]
    and edx, 0xfffffff8
    .ifdef PROJECT_STOCK_SIZE
        cmp edx, 0x10000000
        jne original
        movq xmm2, QWORD PTR [esp + 0xc]
        mulps xmm2, XMMWORD PTR [half_size]
        movq QWORD PTR [esp + 0xc], xmm2
        jmp 0xf94c04
    .endif
    .ifdef PROJECT_LAYOUT
        cmp edx, 0x60000000
        je preferred_scaled
    .endif
    .ifdef PREVIOUS_PREFERRED
        jmp original
    .else
        cmp edx, 0x40000000
        jne original
    .endif
preferred_scaled:
    movq xmm2, QWORD PTR [esp + 0xc]
    .ifdef UI_SCALE_150
        mulps xmm2, XMMWORD PTR [ui_geometry_scale]
    .else
        addps xmm2, xmm2
    .endif
    movq QWORD PTR [esp + 0xc], xmm2
original:
    .ifdef PREVIOUS_PREFERRED
        jmp PREVIOUS_PREFERRED
    .else
        jmp 0xf94c04
    .endif

.ifdef PROJECT_LAYOUT
.globl project_layout_size
project_layout_size:
    mov edx, DWORD PTR [esi + 0x25c]
    and edx, 0xfffffff8
    cmp edx, 0x60000000
    jne layout_original
    movq xmm5, QWORD PTR [esp + 0x10]
    .ifdef UI_SCALE_150
        mulps xmm5, XMMWORD PTR [ui_geometry_scale]
    .else
        addps xmm5, xmm5
    .endif
    movq QWORD PTR [esp + 0x10], xmm5
layout_original:
    jmp 0xf94fe5
.endif

.ifdef PROJECT_STOCK_SIZE
    .p2align 4
half_size:
    .float 0.5, 0.5, 0.5, 0.5
.endif
