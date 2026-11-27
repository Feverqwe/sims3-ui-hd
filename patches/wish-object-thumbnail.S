.intel_syntax noprefix
.text
.globl wish_object_thumbnail

wish_object_thumbnail:
    # The stock tier enumeration ignores both high-only request flags.
    cmp DWORD PTR [ebp+0x48], 0x80000000
    je wish_guid
    cmp DWORD PTR [ebp+0x48], 0x40000000
    jne stock_thumb
    mov eax, [ebp+0x18]
    or eax, [ebp+0x1c]
    jnz alias_miss
    mov eax, [ebp+0x38]
    or eax, [ebp+0x3c]
    jnz alias_miss
    cmp DWORD PTR [ebp+0x28], 1
    jne alias_miss
    cmp DWORD PTR [esp+0xb0], 0x319e4f1d
    jne alias_miss
    # Direct descriptors are resolved by the renderer, after this hook.
    # Use the same storage mapper with the original request fields.
    lea edx, [esp+0x30]
    sub esp, 16
    mov ecx, esp
    xor eax, eax
    mov [ecx+8], eax
    mov [ecx+12], eax
    push 0
    push 0
    push DWORD PTR [edx+0x110]
    push DWORD PTR [edx+0x10c]
    movzx eax, BYTE PTR [edx+0x114]
    push eax
    push ecx
    push DWORD PTR [edx+0x100]
    push DWORD PTR [edx+0xfc]
    push DWORD PTR [ebp+0x28]
    lea eax, [edx+0x78]
    push eax
    call 0xd4b950
    add esp, 40
    mov edx, esp
    add esp, 16
    jmp verify_storage
wish_guid:
    mov eax, [ebp+0x18]
    or eax, [ebp+0x1c]
    jz stock_thumb
object_medium:
    cmp DWORD PTR [ebp+0x28], 1
    jne alias_miss
    cmp DWORD PTR [esp+0xb0], 0x319e4f1d
    jne alias_miss
    mov edx, [esp+0x30]
    test edx, edx
    jz alias_miss
    cmp edx, [esp+0x34]
    je alias_miss
verify_storage:
    cmp DWORD PTR [edx+8], 0x0580a2b5
    jne alias_miss
    mov eax, [edx+12]
    test eax, eax
    jz alias_key
    cmp DWORD PTR [ebp+0x48], 0x40000000
    jne alias_miss
    cmp eax, 0xff
    ja alias_miss
alias_key:
    # Keep variants of the same instance in separate PNG groups.
    xor eax, 0x41544c32
    push 0x2f7d0004
    push eax
    mov ecx, [edx+4]
    mov eax, [edx]
    xor ecx, 0x8c1d79a3
    xor eax, 0x7d628b5e
    push ecx
    push eax
    call 0x77f350
    add esp, 16
    test eax, eax
    jz alias_miss
    mov esi, eax
    # The alias doubles the padded backing. Keep the original logical size
    # and sample only the 54-pixel region, including its filtered edge.
    mov edx, [edi]
    mov ecx, edi
    push esi
    call DWORD PTR [edx+0xcc]
    mov DWORD PTR [eax+0x14], 0x3f580000
    mov DWORD PTR [eax+0x18], 0x3f580000
    mov DWORD PTR [eax+0x1c], 64
    mov DWORD PTR [eax+0x20], 64
    jmp 0x782eb4

alias_miss:
    # Direct callers already have a pending Large fallback. Return without
    # queuing Medium so they can run that path themselves.
    cmp DWORD PTR [ebp+0x48], 0x40000000
    jne stock_thumb
    xor esi, esi
    jmp 0x782eb4

stock_thumb:
    mov ecx, [ebp+0x40]
    xor esi, esi
    jmp 0x782e3a

.section .note.GNU-stack,"",@progbits
