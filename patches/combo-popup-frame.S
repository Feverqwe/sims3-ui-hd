.intel_syntax noprefix
.text
.globl _start
_start:
    # Keep these two tables in site order for the PE builder.
    .macro entry label
        .byte 0xe9
        .long \label - . - 4
    .endm
    entry popup_gutters
    entry popup_anchor
    entry vertical_start
    entry vertical_bounds
    entry horizontal_start
    entry horizontal_bounds
    entry grid_frame
    .irp label,gutters,anchor,v_start,v_bounds,h_start,h_bounds,draw
    resume_\label:
        .byte 0xe9
        .long 0
    .endr

    .set grid_flags, 0x254
    .set popup_frame, 0x40000000

    # The PE builder writes the selected scale into this immediate.
frame_scale:
    mov eax, 0x40000000
    ret

    .macro grid_border_bits
        mov eax, 0x3f800000
        test DWORD PTR [esi+grid_flags], popup_frame
        jz 8f
        call frame_scale
    8:
    .endm

    .macro grid_border_xmm
        pushfd
        push eax
        grid_border_bits
        movd xmm3, eax
        pop eax
        popfd
    .endm

popup_gutters:
    # ESI is the IGrid subobject in the WinGrid allocated for this popup.
    pushfd
    or DWORD PTR [esi+4], popup_frame
    push eax
    call frame_scale
    movd xmm0, eax
    pop eax
    popfd
    jmp resume_gutters

popup_anchor:
    cvtsi2ss xmm1, eax
    push eax
    call frame_scale
    push eax
    mulss xmm1, DWORD PTR [esp]
    lea esp, [esp+4]
    pop eax
    mov eax, [edx+0x34]
    jmp resume_anchor

vertical_start:
    grid_border_xmm
    jmp resume_v_start

vertical_bounds:
    grid_border_xmm
    subss xmm0, xmm3
    addss xmm2, xmm3
    jmp resume_v_bounds

horizontal_start:
    grid_border_xmm
    addss xmm1, xmm3
    movss [esp+0x1c], xmm1
    jmp resume_h_start

horizontal_bounds:
    grid_border_xmm
    addss xmm1, xmm3
    subss xmm0, xmm3
    jmp resume_h_bounds

grid_frame:
    pushfd
    push eax
    grid_border_bits
    push eax
    fld DWORD PTR [esp]
    lea esp, [esp+4]
    pop eax
    popfd
    movss xmm0, [esi+0x4c]
    jmp resume_draw

.section .note.GNU-stack,"",@progbits
