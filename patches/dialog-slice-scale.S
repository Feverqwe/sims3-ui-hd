.intel_syntax noprefix
.code32
.text
.ifdef UI_SCALE_150
    .include "ui-geometry-scale.inc"
.endif
.globl dialog_blit_mode
.globl dialog_slice_scale

.equ doubled_nine_slice, 0x80000002

dialog_blit_mode:
    cmp ebx, doubled_nine_slice
    je nine_slice
    cmp ebx, 3
    ja draw_done
    jmp 0x52147a
nine_slice:
    jmp 0x521531
draw_done:
    jmp 0x521994

dialog_slice_scale:
    movaps xmm2, xmm0
    cmp ebx, doubled_nine_slice
    jne write_scale
    .ifdef UI_SCALE_150
        mulss xmm2, DWORD PTR [ui_geometry_scale]
    .else
        addss xmm2, xmm2
    .endif
write_scale:
    movss [eax], xmm2
    movss [eax+4], xmm2
    jmp 0x521558
