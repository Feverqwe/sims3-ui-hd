.text
.intel_syntax noprefix

// Stack arguments: bucket head, key pointer, hash.
// Compare the four key fields together and return the first matching node.
    mov eax, [esp + 4]
    test eax, eax
    jz finish
    mov ecx, [esp + 8]
    movdqu xmm0, [ecx]
next:
    movdqu xmm1, [eax]
    pcmpeqd xmm1, xmm0
    pmovmskb ecx, xmm1
    cmp ecx, 0xffff
    je finish
    mov eax, [eax + 16]
    test eax, eax
    jnz next
finish:
    ret 12
