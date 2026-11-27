.intel_syntax noprefix
.code32
.text
.globl grouped_standalone_density

grouped_keys:
    .incbin "grouped-keys.bin"

/* The texture carries the actual backing key, including the group used
 * by the resource manager. Keep the old constructor path on a miss.
 */
grouped_standalone_density:
    pushad
    mov ebx, [esi + 4]
    test ebx, ebx
    jz legacy
    cmp dword ptr [ebx], 0x0101c7ac
    jne legacy
    mov edx, [ebx + 0x1c]
    test edx, edx
    jz legacy
    cmp edx, 0x41544c32
    je legacy
    mov edi, [ebx + 0x10]
    mov esi, [ebx + 0x14]
    push ecx
    xor ebx, ebx
    mov ebp, [grouped_keys]
next_png:
    cmp ebx, ebp
    jae grouped_miss
    lea ecx, [ebx + ebp]
    shr ecx, 1
    lea eax, [ecx + ecx*4]
    lea eax, [grouped_keys + 4 + eax*4]
    cmp edx, [eax]
    jne different_key
    cmp esi, [eax + 8]
    jne different_key
    cmp edi, [eax + 4]
    jne different_key
    mov ecx, [esp]
    cmp [eax + 12], ecx
    jne grouped_miss
    mov edx, [esp + 32]
    mov edx, [edx + 4]
    cmp [eax + 16], edx
    jne grouped_miss
    add esp, 4
    popad
    mov edx, [eax + 4]
    shr ecx, 1
    shr edx, 1
    mov [esi + 0x1c], ecx
    jmp 0x50a5ad
different_key:
    jb lower_half
    lea ebx, [ecx + 1]
    jmp next_png
lower_half:
    mov ebp, ecx
    jmp next_png
grouped_miss:
    add esp, 4
legacy:
    popad
    jmp 0xf94a30
