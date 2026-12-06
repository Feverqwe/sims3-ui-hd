.intel_syntax noprefix
.code32
.text
.include "ui-geometry-scale.inc"
.globl compact_mask_mode
.globl compact_mask_bounds_height
.globl compact_mask_bounds_width
.globl compact_mask_point_x
.globl compact_mask_point_y
.globl compact_mask_frame_mode
.globl compact_mask_glow_mode

.globl mask_coordinate_scale

compact_mask_mode:
    mov ebp, [edi+0x54]
    mov ecx, [eax]
    cmp ebp, compact_nine_slice
    jne 0x1290005
    mov ebx, [eax+4]
    mov DWORD PTR [esp+0x18], 0
    mov edx, [esp+0x34]
    test edx, edx
    jz compact_project_mask
    cmp DWORD PTR [edx], projected_scrollbar_mask_state
    je compact_mask_ready
compact_project_mask:
    xor ebp, ebp
compact_mask_ready:
    jmp 0x53dfb7

# Project the bounds and point into the coordinate space of the doubled mask.
# Retain the native cap math and its final truncation to an integer texel.
.macro project_mask_coordinate coordinate, ready
    # EBP is scratch after native mode dispatch. Zero marks a compact input.
    test ebp, ebp
    jnz \ready
    divss \coordinate, [mask_coordinate_scale]
.endm

compact_mask_bounds_height:
    movss xmm5, [esi+0xc]
    subss xmm5, [esi+4]
    project_mask_coordinate xmm5, bounds_height_ready
bounds_height_ready:
    jmp 0x53dfd3

compact_mask_bounds_width:
    movss xmm0, [esi+8]
    subss xmm0, [esi]
    project_mask_coordinate xmm0, bounds_width_ready
bounds_width_ready:
    jmp 0x53dff7

compact_mask_point_x:
    mov eax, [ecx]
    cvtsi2ss xmm2, eax
    project_mask_coordinate xmm2, point_x_ready
    # The leading cap uses the integer directly.
    cvttss2si eax, xmm2
point_x_ready:
    jmp 0x53e065

compact_mask_point_y:
    mov eax, [ecx+4]
    cvtsi2ss xmm0, eax
    project_mask_coordinate xmm0, point_y_ready
    cvttss2si eax, xmm0
point_y_ready:
    jmp 0x53e0e8

compact_mask_frame_mode:
    mov ecx, [esi+0x54]
    cmp ecx, compact_nine_slice
    je frame_nine_slice
    cmp ecx, 0x102
    jne 0x129006c
frame_nine_slice:
    mov ecx, 2
    jmp 0x129006c

compact_mask_glow_mode:
    mov eax, [esi+0x54]
    cmp eax, compact_nine_slice
    je glow_nine_slice
    cmp eax, 0x102
    jne 0x1290083
glow_nine_slice:
    mov eax, 2
    jmp 0x1290083

.p2align 2
mask_coordinate_scale:
    .float 0.75

.section .note.GNU-stack,"",@progbits
