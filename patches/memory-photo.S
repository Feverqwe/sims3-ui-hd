.intel_syntax noprefix
.text
.global memory_photo_size
memory_photo_size:
    mov eax, 512
    cmp DWORD PTR [esi+8], 0
    jne write_size
    mov ecx, DWORD PTR [0x11cecc8]
    jecxz write_size
    mov ecx, DWORD PTR [ecx+0xe0]
    jecxz write_size
    cmp DWORD PTR [ecx+0x74], 1024
    jb write_size
    cmp DWORD PTR [ecx+0x78], 1024
    jb write_size
    add eax, eax
write_size:
    mov [esi+0x80], eax
    mov [esi+0x84], eax
    pop esi
    mov esp, ebp
    pop ebp
    ret 0x24
