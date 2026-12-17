.intel_syntax noprefix
.text

// Appended to the verified .candflt section. Known object families use the
// native ordering and live fields. Only a proven rejection advances the row.
.set filter_base, 0x12bf740
.macro stock_jump target
    .byte 0xe9
    .long \target - (filter_base + (. - candidate_filter) + 4)
.endm

candidate_filter:
    test ebp, ebp
    jz stock_prefix
inspect_row:
    mov eax, [esp + 0x40]
    test eax, eax
    jz stock_prefix
    mov edx, [eax + 0x3c]
    cmp edx, [eax + 0x38]
    jne stock_prefix
    mov ecx, [esi + 8]
    test ecx, ecx
    jz stock_prefix
    mov edx, [ecx]
    cmp edx, 0xfebf90
    je wrapper
    cmp edx, 0xfeae08
    je special
    mov eax, edx
    shr eax, 3
    and eax, 7
    // CMP EDX,[EAX*4+disp32], with a fixed table address and no COFF relocation.
    .byte 0x3b, 0x14, 0x85
    .long filter_base + direct_tables - candidate_filter
    jne stock_prefix
    mov eax, [ecx + 0x14]
    cmp eax, [ebp + 8]
    jne direct_type
    mov eax, [ecx + 0x18]
    cmp eax, [ebp + 0xc]
    je reject
direct_type:
    cmp ecx, [esi + 8]
    jne stock_state
    movsx eax, byte ptr [ecx + 0x35]
    jmp stock_type

special:
    mov eax, [ecx + 0x14]
    cmp eax, [ebp + 8]
    jne special_state
    mov eax, [ecx + 0x18]
    cmp eax, [ebp + 0xc]
    je reject
special_state:
    cmp ecx, [esi + 8]
    jne stock_state
    cmp byte ptr [ecx + 0x48], 0
    jne reject
    mov eax, 10
    jmp stock_type

wrapper:
    mov eax, [ecx + 0xc]
    test eax, eax
    jz stock_prefix
    mov edx, [eax]
    cmp dword ptr [edx + 0x7c], 0x806fe0
    jne stock_prefix
    mov edx, [eax + 0x14]
    cmp edx, [ebp + 8]
    jne wrapper_permission
    mov edx, [eax + 0x18]
    cmp edx, [ebp + 0xc]
    je reject
wrapper_permission:
    cmp ecx, [esi + 8]
    jne stock_prefix
    // The native permission method reads both mask words before decoding
    // the actor code. Keep only that invocation's snapshot on the stack.
    mov eax, [ebp]
    push edi
    mov edi, [ecx + 0x18]
    push dword ptr [ecx + 0x1c]
    mov edx, [esp]
    and edx, edi
    cmp edx, -1
    je wrapper_allowed
    test eax, eax
    jz wrapper_denied
    push ecx
    push eax
    .byte 0xe8
    .long 0x624180 - (filter_base + (. - candidate_filter) + 4)
    add esp, 4
    pop ecx
    and edi, eax
    cmp edi, eax
    jne wrapper_denied
    and dword ptr [esp], edx
    cmp [esp], edx
    jne wrapper_denied
wrapper_allowed:
    add esp, 4
    pop edi
    // Match the native state/type path's fresh receiver and inner lookup.
    cmp ecx, [esi + 8]
    jne stock_state
    mov eax, [ecx + 0xc]
    test eax, eax
    jz stock_state
    mov edx, [eax]
    cmp dword ptr [edx + 0xc], 0x624450
    jne stock_state
    movsx eax, byte ptr [eax + 0x35]
    jmp stock_type
wrapper_denied:
    add esp, 4
    pop edi

reject:
    add ebx, 12
    cmp ebx, [esp + 0x1c]
    je stock_done
    mov edi, [esp + 0x30]
    mov esi, [ebx]
    test esi, esi
    jz reject
    cmp edi, 0x20
    sbb eax, eax
    mov eax, [ebx + eax * 4 + 8]
    bt eax, edi
    jnc reject
    jmp inspect_row

stock_prefix:
    stock_jump 0x12bf380
stock_state:
    stock_jump 0x12bf0c4
stock_type:
    stock_jump 0x12bf0e8
stock_done:
    stock_jump 0x12bf260

direct_tables:
    .long 0, 0xfeb848, 0xfebd10, 0xfeba98, 0, 0x1020ae8, 0, 0xfebe38
