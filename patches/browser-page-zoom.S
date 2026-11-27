.intel_syntax noprefix
.text
.globl _start
_start:
    mov eax, [edx+0xc]
    call eax

    # The supported BrowserWin template doubles from 956 x 600.
    movss xmm0, [esi+0x518]
    subss xmm0, [esi+0x510]
    movd eax, xmm0
    cmp eax, 0x44ef0000
    jne resume
    movss xmm0, [esi+0x51c]
    subss xmm0, [esi+0x514]
    movd eax, xmm0
    cmp eax, 0x44960000
    jne resume

    # Tick can release the view. Re-read it and identify the shipped DLL ABI.
    mov ecx, [esi+0x254]
    test ecx, ecx
    jz resume
    mov edx, [ecx]
    mov eax, [edx+0xc]
    cmp DWORD PTR [eax], 0xa10cec83
    jne resume
    sub eax, 0x121d0
    push edi
    mov edi, [ecx+8]
    test edi, edi
    jz done
    add eax, 0x12ee0
    cmp [edx+0x104], eax
    jne done
    mov edx, [edi]
    add eax, 0x2d20d0 - 0x12ee0
    cmp [edx+0x108], eax
    jne done
    cmp BYTE PTR [edi+0x4c], 0
    jne check_load
    cmp DWORD PTR [edi+0x48], 0x40000000
    je done

check_load:
    # The initial empty document also has zero progress. Wait until the
    # frame loader has received content and completed the real load.
    mov eax, [edi+8]
    test eax, eax
    jz done
    mov eax, [eax+0x18]
    test eax, eax
    jz done
    mov eax, [eax]
    test eax, eax
    jz done
    mov eax, [eax+4]
    test eax, eax
    jz done
    cmp DWORD PTR [eax+0x30], 2
    jne done
    cmp BYTE PTR [eax+0x191], 1
    je check_progress

    # A completed ImageDocument does not set the HTML received-content flag.
    mov eax, [eax+0x2b0]
    test eax, eax
    jz done
    mov edx, [edi]
    mov edx, [edx+0x108]
    add edx, 0x35d190 - 0x2d20d0
    cmp [eax], edx
    jne done
check_progress:
    mov edx, [ecx]
    call DWORD PTR [edx+0x104]
    ftst
    fnstsw ax
    fstp st(0)
    and ah, 0x45
    cmp ah, 0x40
    jne done

    mov ecx, edi
    mov edx, [ecx]
    push 0x40000000
    call DWORD PTR [edx+0x108]
done:
    pop edi
resume:
    jmp 0x9ebebf
