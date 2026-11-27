.intel_syntax noprefix
.text

# The scheduler has obtained its renderer and queue item in eax and edx.
# Keep the original request fields and dispatch both forms through the same tail.
    mov [esp+0x0c], ebx
    cmp BYTE PTR [edx+0x24], bl
    mov ecx, 0x9dc8d0
    mov esi, 0x9dd990
    cmove ecx, esi
    mov [esp+0x10], ecx
    mov [esp+0x14], edi
    mov [esp+0x18], bl
    mov esi, [edx+0x08]
    mov [esp+0x1c], esi
    mov ecx, [edx+0x0c]
    mov [esp+0x30], ecx
    mov ecx, [edx+0x10]
    mov [esp+0x34], ecx
    mov edi, [edx+0x14]
    mov [esp+0x28], edi
    mov ecx, [edx+0x18]
    mov [esp+0x2c], ecx
    mov ecx, [edx+0x1c]
    mov [esp+0x38], ecx

    cmp BYTE PTR [edx+0x25], bl
    mov ebx, 256
    jne packed
    mov edx, ebx
    test esi, esi
    jz sizes
    cmp edi, 473
    jl sizes
    lea ecx, [esi-5]
    cmp ecx, 3
    jbe sizes
    add edx, edx

# The saved-photo worker shares this scheduler but uses a different callback.
# Only image requests can use PlayFlow's larger output.
    cmp DWORD PTR [esp+0x10], 0x9dc8d0
    jne sizes
    cmp esi, 1
    jne sizes
    cmp edi, 1024
    jl sizes
    cmp DWORD PTR [esp+0x2c], edx
    jl sizes
    mov ecx, DWORD PTR [0x11cecc8]
    jecxz sizes
    mov ecx, [ecx+0xe0]
    jecxz sizes
    lea edi, [edx+edx]
    cmp [ecx+0x74], edi
    jb sizes
    cmp [ecx+0x78], edx
    jb sizes
    mov ebx, edx
    mov edx, edi
    jmp sizes

packed:
    add ebx, ebx
    mov edx, ebx
sizes:
    mov [esp+0x20], edx
    mov [esp+0x24], ebx
    mov edx, [eax]
    mov edx, [edx+0x34]
    lea ecx, [esp+0x0c]
    push ecx
    mov ecx, eax
    call edx
    pop ebx
    pop edi
    pop esi
    add esp, 0x30
    ret

.org 223, 0xcc
