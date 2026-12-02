.intel_syntax noprefix
.code32
.text
.ifdef UI_SCALE_150
    .include "ui-geometry-scale.inc"
.endif
.globl button_slice_state
.globl button_slice_scale

.equ standard_button_drawable, 0xfbb534
.equ doubled_preferred_size, 0x40000000
.equ doubled_slice_state, 0x55495332

button_slice_state:
    cmp eax, standard_button_drawable
    jne dispatch
    mov edx, [esi+0x25c]
    and edx, 0xfffffff8
    cmp edx, doubled_preferred_size
    jne dispatch
    # The legacy drawable reads the selection from the first draw-state word.
    # Pass the corner scale in the otherwise unused second word.
    mov DWORD PTR [esp+0x14], doubled_slice_state
dispatch:
    mov eax, [eax+0x10]
    lea edx, [esp+0x10]
    jmp 0x518767

button_slice_scale:
    mov edx, [ebp+0x10]
    cmp DWORD PTR [edx+4], doubled_slice_state
    jne write_scale
    .ifdef UI_SCALE_150
        mulss xmm0, DWORD PTR [ui_geometry_scale]
    .else
        addss xmm0, xmm0
    .endif
write_scale:
    movss [eax], xmm0
    movss [eax+4], xmm0
    jmp 0x518c30
