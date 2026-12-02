.intel_syntax noprefix
.text
.ifdef UI_SCALE_150
    .include "browser-scale-150.inc"
.endif
.globl browser_scrollbar_install
# cdecl (DLL base, VirtualProtect, FlushInstructionCache)
browser_scrollbar_install:
    push ebp
    mov ebp, esp
    push ebx
    push esi
    push edi
    sub esp, 8
    mov ebx, [ebp+8]
    cmp DWORD PTR [ebx+0x3780cc], 0
    jne .Lunsupported

    # Accept an untouched stock DLL or this same patch already installed.
    mov edi, 1
    cmp DWORD PTR [ebx+0x371558], 5
    je .Lmetrics
    .ifdef UI_SCALE_150
        cmp DWORD PTR [ebx+0x371558], browser_scrollbar_marker
    .else
        cmp DWORD PTR [ebx+0x371558], 10
    .endif
    jne .Lunsupported
    inc edi
.Lmetrics:
    call .Lpc
.Lpc:
    pop esi
    add esi, .Lstock_metrics - .Lpc
    xor ecx, ecx
.Lmetric:
    movzx eax, BYTE PTR [esi+ecx]
    .ifdef UI_SCALE_150
        cmp edi, 1
        je .Lcompare_metric
        lea eax, [eax+eax*2+1]
        shr eax, 1
.Lcompare_metric:
    .else
        imul eax, edi
    .endif
    cmp [ebx+0x371528+ecx*4], eax
    jne .Lunsupported
    inc ecx
    cmp ecx, 13
    jb .Lmetric
    add esi, .Lpatches - .Lstock_metrics
    mov [ebp-20], esi
.Lsite:
    mov edx, [esi]
    test edx, edx
    jz .Lverified
    add edx, ebx
    cmp edi, 2
    je .Lcheck_call
    xor ecx, ecx
.Lbyte:
    mov al, [esi+ecx+12]
    cmp [edx+ecx], al
    jne .Lunsupported
    inc ecx
    cmp ecx, [esi+8]
    jb .Lbyte
    jmp .Lnext
.Lcheck_call:
    cmp BYTE PTR [edx], 0xe8
    jne .Lunsupported
    call .Ldisplacement
    cmp [edx+1], eax
    jne .Lunsupported
.Lnext:
    add esi, 24
    jmp .Lsite

.Lverified:
    cmp edi, 2
    je .Lenabled
    cmp DWORD PTR [ebp+12], 0
    je .Lunsupported
    cmp DWORD PTR [ebp+16], 0
    je .Lunsupported
    lea edi, [ebx+0x5e000]
    lea eax, [ebp-16]
    push eax
    push 0x40
    push 0x1000
    push edi
    call DWORD PTR [ebp+12]
    test eax, eax
    jz .Lunsupported

    mov esi, [ebp-20]
.Linstall:
    mov edx, [esi]
    test edx, edx
    jz .Lrestore
    add edx, ebx
    call .Ldisplacement
    mov BYTE PTR [edx], 0xe8
    mov [edx+1], eax
    mov ecx, 5
.Lpad:
    cmp ecx, [esi+8]
    jae .Linstalled
    mov BYTE PTR [edx+ecx], 0x90
    inc ecx
    jmp .Lpad
.Linstalled:
    add esi, 24
    jmp .Linstall

.Lrestore:
    lea eax, [ebp-20]
    push eax
    push DWORD PTR [ebp-16]
    push 0x1000
    push edi
    call DWORD PTR [ebp+12]
    test eax, eax
    jz .Lunsupported
    push 0x1000
    push edi
    push -1
    call DWORD PTR [ebp+16]
    test eax, eax
    jz .Lunsupported

    xor ecx, ecx
.Lscale:
    .ifdef UI_SCALE_150
        mov eax, [ebx+0x371528+ecx*4]
        lea eax, [eax+eax*2+1]
        shr eax, 1
        mov [ebx+0x371528+ecx*4], eax
    .else
        shl DWORD PTR [ebx+0x371528+ecx*4], 1
    .endif
    inc ecx
    cmp ecx, 13
    jb .Lscale
.Lenabled:
    mov eax, 1
    jmp .Lreturn
.Lunsupported:
    xor eax, eax
.Lreturn:
    add esp, 8
    pop edi
    pop esi
    pop ebx
    pop ebp
    ret

.Ldisplacement:
    mov eax, [esi+4]
    lea eax, [eax+esi-1]
    sub eax, edx
    ret

.Lstock_metrics:
    .byte 15, 15, 15, 15, 15, 15, 28, 14, 3, 15, 15, 26, 5
.balign 4
.Lpatches:
    .long 0x5e811, browser_scrollbar_arrow - ., 9
    .byte 0x6a, 0x03, 0x56, 0x53, 0x51, 0x8b, 0xc8, 0xff, 0xd2, 0, 0, 0
    .long 0x5e460, browser_scrollbar_bevel - ., 6
    .byte 0x55, 0x8b, 0xec, 0x83, 0xe4, 0xf8, 0, 0, 0, 0, 0, 0
    .long 0x5e8bd, browser_scrollbar_thumb_length - ., 5
    .byte 0xe8, 0xde, 0x35, 0x29, 0x00, 0, 0, 0, 0, 0, 0, 0
    .long 0x5e94e, browser_scrollbar_thumb_position - ., 5
    .byte 0xe9, 0x4d, 0x35, 0x29, 0x00, 0, 0, 0, 0, 0, 0, 0
    .long 0
