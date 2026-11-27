.intel_syntax noprefix
.text
.global world_preview_stream

# Replaces the world metadata reader's call to the bitmap decoder. The
# replacement PNG is a separate archive resource identified by the original
# stream's byte length and fingerprint. Decode it into the original bitmap.
world_preview_stream:
    push ebp
    mov ebp, esp
    push ebx
    push esi
    push edi
    sub esp, 1048
    mov [ebp-16], ecx
    mov esi, [ebp+4]
    test esi, esi
    jz stock

    mov ecx, esi
    mov eax, [esi]
    call [eax+0x1c]                # GetSize
    mov [ebp-20], eax
    call load_table_address
load_table_address:
    pop edi
    add edi, preview_sources - load_table_address
find_length:
    mov eax, [edi]
    test eax, eax
    jz stock
    cmp eax, [ebp-20]
    je fingerprint
    add edi, 28
    jmp find_length

fingerprint:
    mov [ebp-24], edi
    mov dword ptr [ebp-28], 0x84222325
    mov dword ptr [ebp-32], 0xcbf29ce4
read_block:
    mov ebx, [ebp-20]
    mov eax, 1024
    cmp ebx, eax
    cmova ebx, eax
    sub [ebp-20], ebx
    push ebx
    lea eax, [ebp-1060]
    push eax
    mov ecx, esi
    mov eax, [esi]
    call [eax+0x30]                # Read
    cmp eax, ebx
    jne rewind_stock

    mov ecx, [ebp-28]
    mov edi, [ebp-32]
    lea ebx, [ebp-1060]
    lea esi, [ebx+eax]
hash_byte:
    xor cl, [ebx]
    mov eax, ecx
    mov edx, 0x1b3
    mul edx
    imul edi, edi, 0x1b3
    add edi, edx
    shl ecx, 8
    add edi, ecx
    mov ecx, eax
    inc ebx
    cmp ebx, esi
    jne hash_byte
    mov [ebp-28], ecx
    mov [ebp-32], edi
    mov esi, [ebp+4]
    cmp dword ptr [ebp-20], 0
    jne read_block

    mov edi, [ebp-24]
    mov ebx, [edi]
match_digest:
    cmp [edi], ebx
    jne rewind_stock
    cmp [edi+4], ecx
    jne next_digest
    mov eax, [ebp-32]
    cmp [edi+8], eax
    je matched
next_digest:
    add edi, 28
    jmp match_digest

matched:
    call rewind
    test al, al
    jz stock
    call 0x72f1c0                  # Scoped resource reader singleton
    test eax, eax
    jz stock
    mov ecx, eax
    mov edx, [eax]
    mov dword ptr [ebp-20], 0
    push 6
    push 1
    push 0
    lea eax, [ebp-20]
    push eax
    lea eax, [edi+12]
    push eax
    call [edx+4]
    mov ebx, [ebp-20]
    test ebx, ebx
    jz stock
    test al, al
    jz release_stock
    mov ecx, ebx
    mov eax, [ebx]
    call [eax+0x18]                # Open resource stream
    test eax, eax
    jz close_stock

    push dword ptr [ebp+16]
    push dword ptr [ebp+12]
    push dword ptr [ebp+8]
    push eax
    mov ecx, [ebp-16]
    call 0x446110
    movzx edi, al
    call close_resource
    mov eax, edi
    test al, al
    jnz complete
    jmp stock

close_stock:
    call close_resource
    jmp stock
release_stock:
    call release_resource
    jmp stock
rewind_stock:
    call rewind
stock:
    mov ecx, [ebp-16]
    lea esp, [ebp-12]
    pop edi
    pop esi
    pop ebx
    pop ebp
    push 0x5a2522
    jmp 0x446110
complete:
    lea esp, [ebp-12]
    pop edi
    pop esi
    pop ebx
    pop ebp
    add esp, 16
    jmp 0x5a2522

rewind:
    push 0
    push 0
    mov ecx, esi
    mov eax, [esi]
    call [eax+0x28]                # SetPosition(0, Begin)
    ret

close_resource:
    mov ecx, ebx
    mov eax, [ebx]
    call [eax+0x20]
release_resource:
    mov ecx, ebx
    mov eax, [ebx]
    call [eax+8]
    ret

.balign 4
preview_sources:
    .incbin "world-preview-sources.bin"
    .long 0
