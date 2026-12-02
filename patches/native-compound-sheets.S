.intel_syntax noprefix
.code32

.text
.ifdef UI_SCALE_150
    .include "ui-geometry-scale.inc"
.endif
# Both WinButton callers pass the measured frame size in EDX and keep the
# owner in ESI. Apply the authored scale to normalized sheet frames.
.globl measure_sheet_frame
measure_sheet_frame:
    cmp DWORD PTR [esi+0x38], 0x00777007
    je sheet_id
    cmp DWORD PTR [esi+0x38], 0x00777000
    jne unchanged
sheet_id:
    cmp DWORD PTR [esi+0x258], 2
    jne unchanged
    cmp DWORD PTR [esi+0x25c], 6
    jne unchanged
    cmp DWORD PTR [edx], 0x42800000
    jne unchanged
    cmp DWORD PTR [edx+4], 0x42800000
    jne unchanged
    mov ecx, [esi+0x204]
    cmp DWORD PTR [ecx], 0xfbe1f4
    jne unchanged
    mov ecx, [ecx+0x0c]
    cmp DWORD PTR [ecx], 0xfbf7e0
    jne unchanged
    cmp DWORD PTR [ecx+0x54], 1
    jne unchanged
    .ifdef UI_SCALE_150
        cmp DWORD PTR [ecx+0x68], ui_scale_bits
    .else
        cmp DWORD PTR [ecx+0x68], 0x40000000
    .endif
    jne unchanged
    .ifdef UI_SCALE_150
        cmp DWORD PTR [ecx+0x6c], ui_scale_bits
    .else
        cmp DWORD PTR [ecx+0x6c], 0x40000000
    .endif
    jne unchanged
    movq xmm0, [edx]
    .ifdef UI_SCALE_150
        mulps xmm0, XMMWORD PTR [ui_geometry_scale]
    .else
        addps xmm0, xmm0
    .endif
    movq [edx], xmm0
unchanged:
    ret

.section .layout,"ax"
.globl layout_sheet_button
layout_sheet_button:
    push eax
    lea edx, [esp+0x14]
    call measure_sheet_frame
    pop eax
    jmp 0xf94ba8

.section .preferred,"ax"
.globl preferred_sheet_button
preferred_sheet_button:
    push eax
    lea edx, [esp+0x10]
    call measure_sheet_frame
    pop eax
    movss xmm2, [esp+0x0c]
    jmp 0x51898b
