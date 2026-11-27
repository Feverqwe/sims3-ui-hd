.intel_syntax noprefix
.text
.globl cas_thumbnail_dispatch, cas_thumbnail_placeholder

cas_thumbnail_dispatch:
    # ScriptCore's generic bridge carries the optional UI image handle. The
    # scoped managed CAS caller puts its body type in the geometry argument.
    cmp DWORD PTR [esp+0x30], 0xca570002
    jne stock_thumbnail
    cmp DWORD PTR [esp+4], 0x034aeecb
.ifndef CAS_PART_ONLY
    je check_tier
    cmp DWORD PTR [esp+4], 0x051df2dd # CompoundBlend facial preset.
check_tier:
.endif
    jne stock_thumbnail
    cmp DWORD PTR [esp+0x24], 2
    jne stock_thumbnail
    mov edx, esp
    push DWORD PTR [edx+0x3c]    # Placeholder handle, extra CAS argument.
    push DWORD PTR [edx+0x28]    # Live update.
    push DWORD PTR [edx+0x24]    # Tier.
    push DWORD PTR [edx+0x20]    # Age and gender.
    push DWORD PTR [edx+0x34]    # CAS body type.
    push DWORD PTR [edx+0x1c]    # Preset index.
    push DWORD PTR [edx+0x10]
    push DWORD PTR [edx+0x0c]
    push DWORD PTR [edx+0x08]
    push DWORD PTR [edx+0x04]
    call 0x782f00
cas_thumbnail_return:
    add esp, 40
    ret

stock_thumbnail:
    push ebp
    mov ebp, esp
    and esp, -8
    jmp 0x782d06

cas_thumbnail_placeholder:
    xor eax, eax
    # Only the alternate caller passes an extra argument. All existing CAS
    # callers retain the original null placeholder and stack contract.
    cmp DWORD PTR [ebp+4], OFFSET FLAT:cas_thumbnail_return
    jne bind_placeholder
    cmp DWORD PTR [ebp+0x2c], 0
    je bind_placeholder
    call 0x7692b0
    mov ecx, eax
    mov edx, [eax]
    push DWORD PTR [ebp+0x2c]
    call DWORD PTR [edx+0xcc]
bind_placeholder:
    push eax
    lea ecx, [esp+8]
    jmp 0x782f68
