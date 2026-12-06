.intel_syntax noprefix
.code32
.text
.global _start
.global resume_download
.global reject_download

_start:
    pushfd
    # Validate only downloads initiated by DownloadPngJob.
    cmp dword ptr [esp+0x1220], 0x89093c
    jne resume
    pushad

    # Read the same buffer pointer and length as the stock file write.
    mov ecx, [ebx]
    mov eax, [ecx+4]
    test eax, eax
    jz reject
    mov esi, [eax+8]
    test esi, esi
    jz reject
    mov eax, [ecx]
    call dword ptr [eax+0x1c]
    cmp eax, 33
    jb reject
    mov ecx, eax
    cmp dword ptr [esi], 0x474e5089
    jne reject
    cmp dword ptr [esi+4], 0x0a1a0a0d
    jne reject
    cmp dword ptr [esi+8], 0x0d000000
    jne reject
    cmp dword ptr [esi+12], 0x52444849  # IHDR
    jne reject
    add esi, 33
    sub ecx, 33
    xor edx, edx

next_chunk:
    cmp ecx, 12
    jb reject
    sub ecx, 12
    mov eax, [esi]
    bswap eax
    cmp eax, ecx
    ja reject
    cmp dword ptr [esi+4], 0x444e4549  # IEND
    je end_chunk
    cmp dword ptr [esi+4], 0x54414449  # IDAT
    jne skip_chunk
    mov edx, 1
skip_chunk:
    lea esi, [esi+eax+12]
    sub ecx, eax
    jmp next_chunk

end_chunk:
    test eax, eax
    jne reject
    test edx, edx
    jz reject
    cmp dword ptr [esi+8], 0x826042ae
    jne reject
    popad
resume:
    popfd
    push 0
    push 0
    push 0
resume_download:
    # The patcher fills the relative jump to the remaining writer setup.
    .byte 0xe9
    .long 0

reject:
    popad
    popfd
reject_download:
    # The original failure path releases the request and its local objects.
    .byte 0xe9
    .long 0
