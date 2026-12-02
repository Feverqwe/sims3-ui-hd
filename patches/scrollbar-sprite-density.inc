# ECX points to the measured drawable. EDX is the original measure state.
# Return 2 for a normalized HD sprite and 1 for a native-sized sprite.
# Clobbers ECX, EDX, XMM0 and XMM1.
.ifndef scrollbar_scale_bits
    .equ scrollbar_scale_bits, 0x40000000
.endif
.globl scrollbar_sprite_density
scrollbar_sprite_density:
    test ecx, ecx
    jz .Lnative_size
    cmp DWORD PTR [ecx], 0xfbf7e0
    jne .Lnative_size
    cmp DWORD PTR [ecx+0x68], scrollbar_scale_bits
    jne .Lnative_size
    cmp DWORD PTR [ecx+0x6c], scrollbar_scale_bits
    jne .Lnative_size
    lea eax, [ecx+0x10]
    push eax
    push edx
    call select_scrollbar_sprite
    test eax, eax
    jz .Lnative_size
    cmp DWORD PTR [eax], 0xfba518
    jne .Lnative_size
    mov edx, [eax+4]
    test edx, edx
    jz .Lnative_size
    cmp DWORD PTR [edx], 0x101c7ac
    jne .Lnative_size
    cmp DWORD PTR [edx+0x30], 0
    jle .Lnative_size
    cmp DWORD PTR [edx+0x34], 0
    jle .Lnative_size
    mov ecx, [eax+0x1c]
    dec ecx
    cmp ecx, 0x3ffffffe
    ja .Lnative_size
    mov ecx, [eax+0x20]
    dec ecx
    cmp ecx, 0x3ffffffe
    ja .Lnative_size

    # The sprite stores UV extents, which can describe a tile inside a larger page.
    movq xmm0, [edx+0x30]
    cvtdq2ps xmm0, xmm0
    movq xmm1, [eax+0x14]
    mulps xmm0, xmm1
    movq xmm1, [eax+0x1c]
    paddd xmm1, xmm1
    cvtdq2ps xmm1, xmm1
    subps xmm0, xmm1
    pslld xmm0, 1
    psrld xmm0, 1
    mov eax, 0x3c800000   # 1/64 texel tolerates float round-off in the stored UVs.
    movd xmm1, eax
    pshufd xmm1, xmm1, 0
    cmpleps xmm0, xmm1
    movmskps eax, xmm0
    and eax, 3
    cmp eax, 3
    jne .Lnative_size
    mov eax, 2
    ret
.Lnative_size:
    mov eax, 1
    ret
