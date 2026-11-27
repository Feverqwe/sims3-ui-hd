.intel_syntax noprefix
.text
.globl allocate_world_bitmap, copy_world_bitmap, world_logical_sprite

allocate_world_bitmap:
    # The outer EAGimex decoder was entered directly by the world reader.
    cmp DWORD PTR [esp+0x54], 0x5a2522
    jne allocate_bitmap
    cmp DWORD PTR [esp+4], 32
    jne allocate_bitmap
    cmp edx, 4096
    ja allocate_bitmap
    cmp ecx, 4096
    ja allocate_bitmap
    add edx, edx
    add ecx, ecx
allocate_bitmap:
    push ecx
    push edx
    mov ecx, edi
    call eax
    jmp 0x44609e

copy_world_bitmap:
    cmp DWORD PTR [esp+0x5c], 0x5a2522
    jne original_bitmap_copy
    .rept 3
    push DWORD PTR [esp+12]
    .endr
    call 0x445a10
    test al, al
    jz bitmap_done
    mov edx, [esi+0x10]
    add edx, edx
    cmp [edi+0x18], edx
    jne bitmap_done
    mov edx, [esi+0x14]
    add edx, edx
    cmp [edi+0x1c], edx
    jne bitmap_done

    # Expand the original BGRA result within the stock allocation while
    # its pixels are still locked. Copy backwards to avoid overlap.
    push ebp
    push ebx
    push esi
    push edi
    mov ebp, [esi+0x14]
    push DWORD PTR [esi+0x10]
    mov ecx, edi
    mov eax, [edi]
    call DWORD PTR [eax+0x40]
    mov ebx, eax
    mov esi, [edi+0x28]
    mov eax, ebp
    imul eax, ebx
    lea edi, [esi+eax*2]
    add esi, eax
expand_row:
    sub esi, ebx
    sub edi, ebx
    mov edx, edi
    sub edx, ebx
    mov ecx, [esp]
expand_column:
    mov eax, [esi+ecx*4-4]
    mov [edi+ecx*8-8], eax
    mov [edi+ecx*8-4], eax
    mov [edx+ecx*8-8], eax
    mov [edx+ecx*8-4], eax
    dec ecx
    jnz expand_column
    mov edi, edx
    dec ebp
    jnz expand_row
    add esp, 4
    pop edi
    pop esi
    pop ebx
    pop ebp
    mov al, 1
bitmap_done:
    ret 12
original_bitmap_copy:
    jmp 0x445a10

world_logical_sprite:
    push DWORD PTR [esp+4]
    call 0x7e8200
    add esp, 4
    test eax, eax
    jz world_sprite_done
    mov edx, [esp+4]
    # A decoded bitmap in this range necessarily took the ×2 allocation.
    cmp DWORD PTR [edx+0x18], 4096
    ja world_sprite_done
    cmp DWORD PTR [edx+0x1c], 4096
    ja world_sprite_done
    shr DWORD PTR [eax+0x1c], 1
    shr DWORD PTR [eax+0x20], 1
world_sprite_done:
    ret

.section .note.GNU-stack,"",@progbits
