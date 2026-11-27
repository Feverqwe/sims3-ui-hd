.intel_syntax noprefix
.text
.globl browser_scrollbar_bevel
browser_scrollbar_bevel:
    pop eax
    sub eax, 0x5e465
    cmp DWORD PTR [eax+0x371558], 10
    jne stock

    # The stock bevel is one highlight pixel, one shadow pixel and a face.
    # Fill the same layers with two-pixel insets in the original clipped context.
    push ebp
    mov ebp, esp
    push ebx
    push esi
    push edi
    sub esp, 24
    mov ebx, eax
    mov edi, [ebp+8]
    mov esi, [ebp+12]
    mov ecx, edi
    lea eax, [ebx+0x4a880]
    call eax
    push esi
    mov ecx, edi
    lea eax, [ebx+0x42420]
    call eax

    movups xmm0, [esi]
    movups [esp], xmm0
    mov DWORD PTR [esp+20], 1
    mov DWORD PTR [esp+16], 0xffc0c0c0
    call fill
    call inset
    mov DWORD PTR [esp+16], 0xff808080
    call fill
    call inset
    mov DWORD PTR [esp+16], 0xffa0a0a0
    call fill

    mov ecx, edi
    lea eax, [ebx+0x4a430]
    call eax
    add esp, 24
    pop edi
    pop esi
    pop ebx
    pop ebp
    ret 16

inset:
    add DWORD PTR [esp+4], 2
    add DWORD PTR [esp+8], 2
    sub DWORD PTR [esp+12], 4
    sub DWORD PTR [esp+16], 4
    ret

fill:
    cmp DWORD PTR [esp+12], 0
    jle empty
    cmp DWORD PTR [esp+16], 0
    jle empty
    lea edx, [esp+4]
    lea eax, [esp+20]
    push 0
    push eax
    push edx
    mov ecx, edi
    lea eax, [ebx+0x43040]
    call eax
empty:
    ret

stock:
    push ebp
    mov ebp, esp
    and esp, -8
    add eax, 0x5e466
    jmp eax
