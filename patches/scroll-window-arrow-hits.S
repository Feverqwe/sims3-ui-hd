.intel_syntax noprefix
.text
.globl _start
_start:
    cmp DWORD PTR [ecx], 0xfbe1f4
    jne 0xf94ab5
    mov eax, [esp+8]
    mov eax, [eax+4]
    mov edx, [ecx+eax*4+0xc]
    test edx, edx
    jz legacy_dispatch
    cmp DWORD PTR [edx], 0xfbf7e0
    jne legacy_dispatch
    cmp DWORD PTR [edx+0x78], 0
    jne legacy_dispatch
    cmp eax, 3
    je double_origin     # Thumb length is calculated from the visible range.
    cmp DWORD PTR [edx+0x68], 0x3fc00000
    jne double_origin
    cmp DWORD PTR [edx+0x6c], 0x3fc00000
    jne legacy_dispatch
    push ecx
    mov ecx, edx
    xor edx, edx
    call 0xf94d40
    pop ecx
    cmp eax, 2
    je compact_rectangle
    jmp 0xf94ab5
double_origin:
    # Rectangular parts at ×2 use the same truncated stock origin as the
    # thumb. Masked parts keep their own dispatch.
    cmp DWORD PTR [edx+0x68], 0x40000000
    jne legacy_dispatch
    cmp DWORD PTR [edx+0x6c], 0x40000000
    je aligned_part
legacy_dispatch:
    mov edx, [esi+0x38]
    cmp edx, 0x05820673
    je standard_track
    sub edx, 0x05820682
    cmp edx, 1
    ja 0xf94a96
    mov eax, [esp+8]
    mov eax, [eax+4]
    cmp eax, 1
    je aligned_part
    cmp eax, 6
    jne 0xf94a96
    jmp aligned_part
standard_track:
    mov eax, [esp+8]
    mov eax, [eax+4]
    cmp eax, 4
    jne 0xf94a96
aligned_part:
    # Use the same sprite-density check as the thumb.
    push ecx
    mov ecx, [ecx+eax*4+0xc]
    xor edx, edx
    call 0xf94d40
    pop ecx
    cmp eax, 2
    je 0xf94fbc
    jmp 0xf94ab5

# Only the hit call sees the projection. WinScrollbar retains the original
# part selection and screen-space rectangles for painting.
compact_rectangle:
    mov edx, [esp]
    sub esp, 8
    push 0
    push 0
    movq xmm0, [edx]
    movq xmm1, [edx+8]
    subps xmm1, xmm0
    divps xmm0, [compact_scale]

    # At triple stock resolution every compact pixel has two integer units.
    # This keeps the half-pixel origin phase without losing pointer precision.
    movaps xmm2, xmm1
    addps xmm2, xmm2
    movq [esp+8], xmm2

    # The last arrow is positioned by subtracting its extent from the window
    # extent. Normalize the window endpoints before that subtraction.
    mov eax, [esp+24]
    cmp DWORD PTR [eax+4], 6
    jne rectangle_pointer
    divps xmm1, [compact_scale]
    movq xmm2, [esi+0x40]
    movq xmm3, [esi+0x48]
    divps xmm2, [compact_scale]
    divps xmm3, [compact_scale]
    subps xmm3, xmm2
    subps xmm3, xmm1
    cmp DWORD PTR [esi+0x280], 1
    jne vertical_end_arrow
    movss xmm0, xmm3
    jmp rectangle_pointer
vertical_end_arrow:
    shufps xmm0, xmm3, 0x54
    shufps xmm0, xmm0, 0x08
rectangle_pointer:
    cvttps2dq xmm0, xmm0
    movdqa xmm1, xmm0
    paddd xmm0, xmm0
    paddd xmm0, xmm1
    movq xmm1, [ebx]
    paddd xmm1, xmm1
    psubd xmm1, xmm0
    movq [ebx], xmm1

    push DWORD PTR [esp+24]
    push ebx
    lea eax, [esp+8]
    push eax
    mov edx, [ecx]
    call DWORD PTR [edx+0x14]
    add esp, 28
    jmp 0xf94aba

.p2align 4
compact_scale: .float 1.5, 1.5, 1.5, 1.5

.section .note.GNU-stack,"",@progbits
