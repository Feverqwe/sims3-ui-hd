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
    cmp DWORD PTR [eax+4], 3
    je compact_thumb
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

# The scaled cache loses the original rounding when the two thumb edges are
# subtracted. Reconstruct the stock axis for the hit call from the track's
# start, the window extent, and the same range and minimum used by layout.
compact_thumb:
    push edi
    push ecx
    xor edi, edi
    cmp DWORD PTR [esi+0x280], 1
    je thumb_axis
    mov edi, 4
thumb_axis:
    movss xmm4, [esi+edi+0x2f0]
    divss xmm4, [compact_scale]
    movss xmm3, [esi+edi+0x48]
    movss xmm2, [esi+edi+0x40]
    divss xmm3, [compact_scale]
    divss xmm2, [compact_scale]
    subss xmm3, xmm2
    movss xmm1, [esi+edi+0x318]
    subss xmm1, [esi+edi+0x310]
    divss xmm1, [compact_scale]
    subss xmm3, xmm1
    subss xmm3, xmm4

    mov eax, [esi+0x268]
    sub eax, [esi+0x264]
    mov edx, [esi+0x26c]
    mov ecx, [esi+0x254]
    sub ecx, [esi+0x264]

    # Smooth grids store range and position in physical pixels.
    cmp DWORD PTR [esi+0x274], 1
    jle thumb_range_ready
    push eax
    mov eax, [esi+0x38]
    sub eax, 0x05820672
    and eax, 0xffffffef
    cmp eax, 1
    pop eax
    ja thumb_range_ready

    .irp value,eax,edx,ecx
        cvtsi2ss xmm1, \value
        divss xmm1, [compact_scale]
        addss xmm1, [half_unit]
        cvttss2si \value, xmm1
    .endr
thumb_range_ready:
    cmp eax, edx
    jle thumb_width_ready
    cvtsi2ss xmm1, edx
    cvtsi2ss xmm2, eax
    mulss xmm1, xmm3
    divss xmm1, xmm2
    sub eax, edx
    cmp ecx, eax
    cmovg ecx, eax

    mov edx, [esi+0x27c]
    cvtsi2ss xmm2, edx
    # Eight is the stock native minimum. Other minima in compact templates
    # are already serialized in screen pixels.
    cmp edx, 8
    je thumb_min_ready
    divss xmm2, [compact_scale]
    addss xmm2, [half_unit]
    cvttss2si edx, xmm2
    cvtsi2ss xmm2, edx
thumb_min_ready:
    maxss xmm1, xmm2
    subss xmm3, xmm1
    cvtsi2ss xmm2, ecx
    mulss xmm3, xmm2
    mov ecx, eax
    shr eax, 1
    cvtsi2ss xmm2, eax
    addss xmm3, xmm2
    cvtsi2ss xmm2, ecx
    divss xmm3, xmm2
    addss xmm4, xmm3
    # Native clipping subtracts the stored endpoints after the far edge
    # has been rounded to float. Keep that rounding in stock units.
    movaps xmm3, xmm4
    addss xmm3, xmm1
    subss xmm3, xmm4
thumb_width_ready:
    mulss xmm3, [triple_unit]
    movss [esp+edi+16], xmm3
    test edi, edi
    jnz thumb_vertical
    movss xmm0, xmm4
    jmp thumb_ready
thumb_vertical:
    shufps xmm0, xmm4, 0x44
    shufps xmm0, xmm0, 0x08
thumb_ready:
    pop ecx
    pop edi
    jmp rectangle_pointer

half_unit: .float 0.5
triple_unit: .float 3
.p2align 4
compact_scale: .float 1.5, 1.5, 1.5, 1.5

.section .note.GNU-stack,"",@progbits
