.intel_syntax noprefix
.code32
.text
.globl legacy_slider_atlas_150

legacy_slider_atlas_150:
    mov edx, [eax+4]
    mov eax, [esi+4]
    test eax, eax
    jz original_atlas_density
    cmp DWORD PTR [eax], 0x0101c7ac
    jne original_atlas_density
    cmp DWORD PTR [eax+0x1c], 0x41544c31
    jne original_atlas_density
    cmp DWORD PTR [eax+0x10], 0x43877ea2
    jne original_atlas_density
    cmp DWORD PTR [eax+0x14], 0x047baf85
    jne original_atlas_density
    cmp ecx, 400
    jne original_atlas_density
    cmp edx, 20
    jne original_atlas_density
    # The legacy track uses the same extent for measurement and end caps.
    # Keep the 400 by 20 texels and publish the compact logical extent.
    mov ecx, 300
    mov edx, 15
    jmp 0xf94a1f

original_atlas_density:
    jmp 0xf94a06

.section .note.GNU-stack,"",@progbits
