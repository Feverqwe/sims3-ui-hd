.intel_syntax noprefix
.code32
.text
.global _start
.global path_size
.global path_address
.global resume_lookup
.global finish_lookup

_start:
    pushad
    mov esi, [esp+0x2c]  # beginning of the stock UTF-16 package path
    mov edi, [esp+0x30]  # end of the path, excluding the terminator
    mov ecx, edi
    sub ecx, esi
    .byte 0xba  # mov edx, size of the Setup package path in bytes
path_size:
    .long 0
    cmp ecx, edx
    jb keep
    mov ebp, edi
    sub ebp, edx
    cmp ebp, esi
    je compare_path

    # The game stores paths relative to its user directory when possible.
    # Accept a leading separator or a Mods directory before the Setup folder.
    mov eax, ebp
    sub eax, esi
    movzx ecx, word ptr [ebp-2]
    cmp cx, '/'
    je prefix
    cmp cx, 0x5c
    jne keep
prefix:
    cmp eax, 2
    je compare_path
    cmp eax, 10
    jb keep
    movzx ecx, word ptr [ebp-10]
    or cx, 0x20
    cmp cx, 'm'
    jne keep
    movzx ecx, word ptr [ebp-8]
    or cx, 0x20
    cmp cx, 'o'
    jne keep
    movzx ecx, word ptr [ebp-6]
    or cx, 0x20
    cmp cx, 'd'
    jne keep
    movzx ecx, word ptr [ebp-4]
    or cx, 0x20
    cmp cx, 's'
    jne keep
    cmp eax, 10
    je compare_path
    cmp word ptr [ebp-12], '/'
    je compare_path
    cmp word ptr [ebp-12], 0x5c
    jne keep

compare_path:
    mov esi, ebp
    .byte 0xba  # mov edx, address of the lowercase UTF-16 Setup package path
path_address:
    .long 0
compare_character:
    movzx eax, word ptr [esi]
    cmp ax, 'A'
    jb compare_separator
    cmp ax, 'Z'
    ja compare_separator
    or ax, 0x20
compare_separator:
    cmp ax, 0x5c
    jne compare_value
    mov ax, '/'
compare_value:
    cmp ax, word ptr [edx]
    jne keep
    add esi, 2
    add edx, 2
    cmp esi, edi
    jb compare_character

    # MainMenu ignores null entries. Keep the original local cleanup.
    popad
    mov dword ptr [esp+8], 0
finish_lookup:
    .byte 0xe9
    .long 0
keep:
    popad
    test byte ptr [esp+0x34], 4
resume_lookup:
    .byte 0xe9
    .long 0
