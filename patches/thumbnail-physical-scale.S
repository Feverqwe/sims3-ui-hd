.intel_syntax noprefix
.text
.globl thumbnail_physical_size, thumbnail_logical_image, thumbnail_archive_rows

thumbnail_physical_size:
    # Supply the original descriptor and tier to the game's size selector.
    .rept 4
    push DWORD PTR [esp+16]
    .endr
    call 0xd4eb30
    mov edx, [esp+12]
    mov ecx, [esp+16]
    shl DWORD PTR [edx], 1
    shl DWORD PTR [ecx], 1
    ret 16

thumbnail_logical_image:
    # The original UVs were computed from the doubled image and backing.
    shr DWORD PTR [esp+8], 1
    shr DWORD PTR [esp+12], 1
    jmp 0x50a5f0

thumbnail_archive_rows:
    # EBP points to the destination surface at the native Bitmap
    # uploader's row-copy call. Use the caller return address to scope
    # scaling to the thumbnail archive-list consumers.
    cmp DWORD PTR [esp+0x60], 0xd54864
    je thumbnail_archive_extent
    cmp DWORD PTR [esp+0x60], 0xd54c34
    jne stock_bitmap_rows

thumbnail_archive_extent:
    # A stock sample occupies more than half of its original power-of-two
    # backing along at least one axis. The other can exceed the old backing
    # when the archived bitmap has a different aspect ratio from the slot.
    cmp DWORD PTR [esp+20], 0
    je stock_bitmap_rows
    cmp DWORD PTR [esp+24], 0
    je stock_bitmap_rows
    mov eax, [esp+20]           # Input bytes per row.
    shr eax, 2
    mov ecx, [ebp+0x14]         # Physical destination width.
    shr ecx, 1
    cmp eax, ecx
    ja check_archive_height
    shr ecx, 1
    cmp eax, ecx
    ja clip_archive_extent
check_archive_height:
    mov eax, [esp+24]           # Input rows.
    mov ecx, [ebp+0x18]         # Physical destination height.
    shr ecx, 1
    cmp eax, ecx
    ja stock_bitmap_rows
    shr ecx, 1
    cmp eax, ecx
    jbe stock_bitmap_rows

clip_archive_extent:
    # Reproduce both bounds of the stock intersection before scaling it.
    mov eax, [ebp+0x14]
    shl eax, 1                  # Half of the destination, in bytes.
    cmp eax, [esp+20]
    cmova eax, [esp+20]
    mov [esp+20], eax
    mov eax, [ebp+0x18]
    shr eax, 1
    cmp eax, [esp+24]
    cmova eax, [esp+24]
    mov [esp+24], eax

    # Duplicate each BGRA texel within the sample rectangle. The native
    # allocation and upload still own clearing, row pitch and publication.
    push ebp
    push ebx
    push esi
    push edi
    mov edi, [esp+20]
    mov esi, [esp+28]
    mov ebx, [esp+24]
    mov ebp, [esp+40]
scale_bitmap_row:
    mov ecx, [esp+36]
    shr ecx, 2
    lea edx, [edi+ebx]
scale_bitmap_pixel:
    lodsd
    mov [edi], eax
    mov [edi+4], eax
    mov [edx], eax
    mov [edx+4], eax
    add edi, 8
    add edx, 8
    dec ecx
    jnz scale_bitmap_pixel
    mov eax, [esp+36]
    sub esi, eax
    add esi, [esp+32]
    add eax, eax
    sub edx, eax
    lea edi, [edx+ebx]
    dec ebp
    jnz scale_bitmap_row
    pop edi
    pop esi
    pop ebx
    pop ebp
    ret

stock_bitmap_rows:
    jmp 0x7d2cf0

.section .note.GNU-stack,"",@progbits
