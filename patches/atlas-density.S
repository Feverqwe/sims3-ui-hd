.intel_syntax noprefix
.code32
.text
.globl atlas_density

/* UIImage constructor, after reading width into ecx and before its stores.
 * esi is the sprite, eax is the physical size pair. The caller has already
 * normalized the UVs against the physical page. Return to their normal writes.
 */
atlas_density:
    mov edx, dword ptr [eax + 4]
    mov eax, dword ptr [esi + 4]
    test eax, eax
    jz store_width
    cmp dword ptr [eax], 0x0101c7ac
    jne store_width
    cmp dword ptr [eax + 0x1c], 0x41544c32
    jne store_width
    shr ecx, 1
    shr edx, 1
store_width:
    mov dword ptr [esi + 0x1c], ecx
    jmp 0x50a5ad
