.intel_syntax noprefix
.code32
.text
.globl measure_checkbox

# WinButton::Layout, just after the drawable's preferred-size call.
# Scale the measured glyph, before the native clamp and caption reservation.
measure_checkbox:
    test al, al
    jz original
    mov ecx, [esi+0x204]
    cmp DWORD PTR [ecx], 0xfbf7e0
    jne original
    cmp DWORD PTR [ecx+0x68], 0x40000000
    jne original
    cmp DWORD PTR [ecx+0x6c], 0x40000000
    jne original
    mov eax, [esi+0x258]
    mov edx, 0x41e00000  # 28, the logical checkbox glyph size
    cmp eax, 2
    je compare_size
    cmp eax, 3
    jne original
    mov edx, 0x41b00000  # 22, the logical radio glyph size
    cmp DWORD PTR [esp+0x14], 0x423c0000  # 47, HUD mode icon height
    jne compare_size
    cmp DWORD PTR [esp+0x10], 0x42300000  # 44, Build
    je scale_size
    cmp DWORD PTR [esp+0x10], 0x42500000  # 52, Buy
    je scale_size
    jmp original
compare_size:
    cmp [esp+0x10], edx
    jne original
    cmp [esp+0x14], edx
    jne original
scale_size:
    movq xmm0, [esp+0x10]
    addps xmm0, xmm0
    movq [esp+0x10], xmm0
original:
    movss xmm5, [esp+0x14]
    jmp 0x51a547
