.intel_syntax noprefix
.code32
.text
.globl standalone_density

/* At UIImage construction, ecx is the width, eax points at the physical
 * dimensions, and esi is the sprite. Only exact group-zero HD PNGs use
 * the standalone table. Forward other images to the atlas density hook.
 */
standalone_density:
    pushad
    mov ebx, dword ptr [esi + 4]
    test ebx, ebx
    jz atlas_path
    cmp dword ptr [ebx], 0x0101c7ac
    jne atlas_path
    cmp dword ptr [ebx + 0x1c], 0
    jne atlas_path
    mov edi, dword ptr [ebx + 0x10]
    mov esi, dword ptr [ebx + 0x14]
    mov edx, dword ptr [eax + 4]
    mov ebp, 0x4b44484b
    mov ebx, dword ptr [ebp]
    add ebp, 4
next_png:
    test ebx, ebx
    jz atlas_path
    cmp dword ptr [ebp], edi
    jne advance
    cmp dword ptr [ebp + 4], esi
    jne advance
    cmp dword ptr [ebp + 8], ecx
    jne atlas_path
    cmp dword ptr [ebp + 12], edx
    jne atlas_path
    popad
    mov edx, dword ptr [eax + 4]
    shr ecx, 1
    shr edx, 1
    mov dword ptr [esi + 0x1c], ecx
    jmp 0x50a5ad
advance:
    add ebp, 16
    dec ebx
    jmp next_png
atlas_path:
    popad
    jmp 0xf94a00
