.intel_syntax noprefix
.code32
.text

.equ use_selected_mode, 0x58ea6e
.equ use_default_mode, 0x58e9d1
.equ min_width, 1920
.ifndef min_height
.equ min_height, 1440
.endif

# ESI owns the stock array of 16-byte modes. EBX is the saved mode index,
# or -1 when the saved mode is missing. Leave an accepted choice intact.
minimum_resolution:
    test ebx, ebx
    js find_mode
    mov edx, ebx
    shl edx, 4
    add edx, [esi+0x78]
    cmp dword ptr [edx], min_width
    jb find_mode
    cmp dword ptr [edx+4], min_height
    jae selected

find_mode:
    push ebp
    push edi
    mov edi, [esi+0x78]
    mov ecx, [esi+0x7c]
    mov ebp, -1

next_mode:
    cmp edi, ecx
    jae done
    cmp dword ptr [edi], min_width
    jb skip_mode
    mov eax, [edi+4]
    cmp eax, min_height
    jb skip_mode
    imul eax, [edi]
    cmp eax, ebp
    jae skip_mode
    mov ebp, eax
    mov ebx, edi
    sub ebx, [esi+0x78]
    shr ebx, 4
skip_mode:
    add edi, 16
    jmp next_mode

done:
    cmp ebp, -1
    pop edi
    pop ebp
    jne selected
    test ebx, ebx
    js fallback
    jmp apply_mode
selected:
    # A saved PseudoResolution can override the selected dimensions.
    # Let the stock branch use the actual mode when that override is too small.
    cmp edi, min_width
    jb clear_pseudo
    cmp dword ptr [esp+0x18], min_height
    jae apply_mode
clear_pseudo:
    xor edi, edi
    mov [esp+0x18], edi
apply_mode:
    xor eax, eax
    mov edx, use_selected_mode
    jmp edx
fallback:
    xor eax, eax
    mov edx, use_default_mode
    jmp edx
