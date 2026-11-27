.intel_syntax noprefix
.code32
.text
.globl select_startup_screen
.include "startup-screen-symbols.S"

select_startup_screen:
    # Replace the call to the stock suffix selector at this one loading site.
    push startup_resume
    push ebx
    push esi
    push ecx
    mov esi, [ecx + 4]
    and esi, 0x1fffff
    or esi, 1
    mov ebx, esi
    mov eax, ebx
    xor ebx, ebx
count_products:
    lea edx, [eax - 1]
    inc ebx
    and eax, edx
    jnz count_products
    cmp ebx, 1
    je base_only

    sub esp, 8
    push esp
    call dword ptr [iat_counter]
    test eax, eax
    jz stock_choice
    mov eax, [esp]
    xor eax, [esp + 4]
    add esp, 8
    # Mix the timestamp before reducing it to the number of eligible variants.
    mov edx, eax
    shr edx, 16
    xor eax, edx
    imul eax, eax, 0x85ebca6b
    mov edx, eax
    shr edx, 13
    xor eax, edx
    imul eax, eax, 0xc2b2ae35
    mov edx, eax
    shr edx, 16
    xor eax, edx
    xor edx, edx
    div ebx
    test edx, edx
    jz selected
skip_product:
    lea eax, [esi - 1]
    and esi, eax
    dec edx
    jnz skip_product
selected:
    bsf ecx, esi
    mov eax, 1
    shl eax, cl
    jmp suffix
base_only:
    mov eax, 1
suffix:
    pop ecx
    pop esi
    pop ebx
    jmp suffix_from_product
stock_choice:
    add esp, 8
    pop ecx
    pop esi
    pop ebx
    jmp stock_suffix

.org 0x100, 0x90
load_startup_text:
    # The layout selector already saved the selected suffix here.
    push dword ptr [esp + 0x10]
    call stock_text_init
    add esp, 4
    jmp text_resume

.org 0x120, 0x90
use_base_layout:
    # The selected layout was missing. Use base tips with the base layout.
    mov dword ptr [esp + 0x10], empty_suffix
    mov eax, base_layout_name
    jmp layout_fallback_resume
