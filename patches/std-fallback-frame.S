.intel_syntax noprefix
.text
.globl _start
_start:
    # The renderer subtracts separate signed constants from the four edges.
    # Keep the style flags and scope the change to StdDrawable's empty path.
    pushfd
    cmp DWORD PTR [esp+0x38], 0x53dc80
    jne stock
    # Match the authored empty, vertically sliced thumb. Tiny UI Fix copies
    # these StdDrawable fields verbatim onto the replacement button.
    cmp DWORD PTR [esi+0x68], 0x40000000
    jne stock
    cmp DWORD PTR [esi+0x6c], 0x40000000
    jne stock
    cmp DWORD PTR [esi+0x54], 1
    je disabled_frame
    cmp DWORD PTR [esi+0x54], 2
    jne stock
    cmp DWORD PTR [esi+0x58], 0
    jne stock
    cmp DWORD PTR [esi+0x5c], 0x3f000000
    jne stock
    cmp DWORD PTR [esi+0x60], 0
    jne stock
    cmp DWORD PTR [esi+0x64], 0x3f000000
    jne stock
    push eax
    mov eax, [esi+0x10]
    or eax, [esi+0x14]
    or eax, [esi+0x18]
    or eax, [esi+0x1c]
    or eax, [esi+0x20]
    or eax, [esi+0x24]
    or eax, [esi+0x28]
    or eax, [esi+0x2c]
    or eax, [esi+0x50]
    or eax, [esi+0x78]
    pop eax
    jne stock
    jmp scale_inset

disabled_frame:
    # WinButton's disabled, untextured fallback uses the authored nine-slice
    # profile. Keep the stock inset for other styles and slice definitions.
    push eax
    and eax, 7
    cmp eax, 1
    pop eax
    jne stock
    cmp DWORD PTR [esi+0x58], 0x3eaaaaab
    jne stock
    cmp DWORD PTR [esi+0x5c], 0x3eaaaaab
    jne stock
    cmp DWORD PTR [esi+0x60], 0x3eaaaaab
    jne stock
    cmp DWORD PTR [esi+0x64], 0x3eaaaaab
    jne stock

scale_inset:
    # Left was inset before this load. Apply the second half there before
    # doubling the signed offsets for the remaining three edges.
    movss xmm0, [esp+0x18]
    subss xmm0, xmm4
    movss [esp+0x18], xmm0
    addss xmm4, xmm4
    movss xmm0, DWORD PTR [0x1074010]
    addss xmm0, xmm0
    jmp resume
stock:
    movss xmm0, DWORD PTR [0x1074010]
resume:
    popfd
    jmp 0x51128b
