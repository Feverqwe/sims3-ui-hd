.intel_syntax noprefix
.text

// Keep the bitwise comparison path within its positive normal priority
// domain. Check before either insertion routine changes the bucket links.
// ECX holds the bucket; the incoming node is the first stack argument.
guard:
    mov eax, [esp + 4]
    mov eax, [eax + 0x24]
    sub eax, 0x3f800000       // 1.0f
    cmp eax, 0x04000000      // bit distance from 1.0f to 256.0f
    jae stock
    .byte 0xe9
    .long 0x12bc3c0 - (HELPER + (. - guard) + 4)
stock:
    .byte 0xe9
    .long 0x61b880 - (HELPER + (. - guard) + 4)
