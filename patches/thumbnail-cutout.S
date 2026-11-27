.intel_syntax noprefix
.text
.globl thumbnail_cutout_hook

thumbnail_cutout_hook:
    # The first request key is referenced by the thumbnail job's vector.
    mov eax, [edi]
    cmp DWORD PTR [eax+8], 0x0580a2b6
    jne thumbnail_cutout_keep_binding
.ifdef EARLY_CUTOUT
    cmp DWORD PTR [ebp+4], 0
    jne thumbnail_cutout_bound
.endif
    mov edx, ebx
    mov ecx, ebp
    call thumbnail_cutout_bind
thumbnail_cutout_bound:
    jmp 0xd5f5f3
thumbnail_cutout_keep_binding:
    mov eax, [ebx+4]
.ifdef EARLY_FULL_FRAME
    mov eax, [eax+4]
    cmp [ebp+4], eax
    je thumbnail_cutout_bound
    push eax
.else
    push DWORD PTR [eax+4]
.endif
    mov ecx, ebp
    call 0x7dbbb0
    jmp 0xd5f5f3

# ECX is the destination backing. EDX is the retained source UIImage.
# Copy the source's active pixels into a separate native managed texture.
thumbnail_cutout_bind:
    push ebp
    mov ebp, esp
    push ebx
    push esi
    push edi
    sub esp, 24
    mov [ebp-16], ecx
    xor ebx, ebx
    mov eax, [edx+4]
    test eax, eax
    jz thumbnail_cutout_original
    mov ebx, [eax+4]
    test ebx, ebx
    jz thumbnail_cutout_original
    mov eax, [edx+0x0c]
    or eax, [edx+0x10]
    jne thumbnail_cutout_done
    cmp DWORD PTR [edx+0x14], 0x3f800000
    jne thumbnail_cutout_padded
    cmp DWORD PTR [edx+0x18], 0x3f800000
    je thumbnail_cutout_original
thumbnail_cutout_padded:
    cmp DWORD PTR [ebx], 0xffccec
    jne thumbnail_cutout_done
    cmp DWORD PTR [edx+0x14], 0x3f580000
    jne thumbnail_cutout_done
    cmp DWORD PTR [edx+0x18], 0x3f580000
    jne thumbnail_cutout_done
    cmp DWORD PTR [ebx+0x14], 64
    jne thumbnail_cutout_done
    cmp DWORD PTR [ebx+0x18], 64
    jne thumbnail_cutout_done
    cmp DWORD PTR [ebx+0x28], 0x3e
    jne thumbnail_cutout_done
    cmp DWORD PTR [ebx+0x2c], 0
    jne thumbnail_cutout_done
    mov eax, [ebx+0x30]
    test eax, eax
    jz thumbnail_cutout_done
    mov [ebp-20], eax

    # IDirect3DTexture9::LockRect, read only, level zero.
    push 0x10
    push 0
    lea ecx, [ebp-28]
    push ecx
    push 0
    push eax
    mov edx, [eax]
    call [edx+0x4c]
    test eax, eax
    js thumbnail_cutout_done
    cmp DWORD PTR [ebp-28], 256
    jl thumbnail_cutout_unlock_source
    mov esi, [ebp-24]
    test esi, esi
    jz thumbnail_cutout_unlock_source

    # A transparent last texel and its transparent neighbor make clamping
    # the cutout equivalent to bilinear sampling across the padded edge.
    lea edx, [esi+53*4+3]
    mov ecx, 54
thumbnail_cutout_right_edge:
    mov al, [edx]
    or al, [edx+4]
    jnz thumbnail_cutout_unlock_source
    add edx, [ebp-28]
    loop thumbnail_cutout_right_edge
    mov edx, [ebp-28]
    imul edx, edx, 53
    lea edi, [esi+edx+3]
    add edx, [ebp-28]
    lea eax, [esi+edx+3]
    mov ecx, 55
thumbnail_cutout_bottom_edge:
    mov dl, [edi]
    or dl, [eax]
    jnz thumbnail_cutout_unlock_source
    add edi, 4
    add eax, 4
    loop thumbnail_cutout_bottom_edge

    push 0
    push 0
    push 0
    push 0
    push 0x10893a0
    push 0x68
    call 0x4e3f90
    add esp, 24
    test eax, eax
    jz thumbnail_cutout_unlock_source
    mov ecx, eax
    call 0x723310
    lea ebx, [eax+0x28]
    mov ecx, ebx
    push 0
    push 2
    push 0x3e
    push 1
    push 54
    push 54
    call 0x619c80
    test al, al
    jz thumbnail_cutout_destroy
    mov eax, [ebx+0x30]
    push 0
    push 0
    lea ecx, [ebp-36]
    push ecx
    push 0
    push eax
    mov edx, [eax]
    call [edx+0x4c]
    test eax, eax
    js thumbnail_cutout_destroy
    cmp DWORD PTR [ebp-36], 216
    jl thumbnail_cutout_reject_destination
    mov edi, [ebp-32]
    test edi, edi
    jz thumbnail_cutout_reject_destination
    mov esi, [ebp-24]
    mov edx, 54
thumbnail_cutout_row:
    mov ecx, 54
    rep movsd
    add esi, [ebp-28]
    add edi, [ebp-36]
    sub esi, 216
    sub edi, 216
    dec edx
    jnz thumbnail_cutout_row
    call thumbnail_cutout_unlock_destination
    test eax, eax
    js thumbnail_cutout_destroy
    call thumbnail_cutout_release_source
    test eax, eax
    js thumbnail_cutout_destroy_unlocked
    # The stock setter acquires the new texture and releases the old one.
    push ebx
    mov ecx, [ebp-16]
    call 0x7dbbb0
    jmp thumbnail_cutout_done

thumbnail_cutout_original:
    push ebx
    mov ecx, [ebp-16]
    call 0x7dbbb0
    jmp thumbnail_cutout_done
thumbnail_cutout_reject_destination:
    call thumbnail_cutout_unlock_destination
thumbnail_cutout_destroy:
    call thumbnail_cutout_release_source
thumbnail_cutout_destroy_unlocked:
    mov ecx, ebx
    mov eax, [ebx]
    push 1
    call [eax]
    jmp thumbnail_cutout_done
thumbnail_cutout_unlock_source:
    call thumbnail_cutout_release_source
thumbnail_cutout_done:
    lea esp, [ebp-12]
    pop edi
    pop esi
    pop ebx
    pop ebp
    ret

thumbnail_cutout_unlock_destination:
    mov eax, [ebx+0x30]
    jmp thumbnail_cutout_unlock
thumbnail_cutout_release_source:
    mov eax, [ebp-20]
thumbnail_cutout_unlock:
    mov edx, [eax]
    pop ecx
    push 0
    push eax
    push ecx
    jmp [edx+0x50]

.ifdef EARLY_CUTOUT
.globl thumbnail_cutout_before_queue
thumbnail_cutout_before_queue:
    mov edx, [ebp+0x10]
    test edx, edx
    jz thumbnail_cutout_queue
.ifdef EARLY_FULL_FRAME
    test edi, edi
    jz thumbnail_cutout_queue
    mov ecx, [ebp+0x0c]
    mov ecx, [ecx]
    cmp DWORD PTR [ecx+0x14], 0x3f800000
    jne thumbnail_cutout_queue
    cmp DWORD PTR [ecx+0x18], 0x3f800000
    jne thumbnail_cutout_queue
    mov ecx, [0x11cecc8]
    test ecx, ecx
    jz thumbnail_cutout_queue
    call 0x60e820
    test al, al
    jz thumbnail_cutout_queue
    mov edx, [ebp+0x10]
    mov ecx, [edx+0x0c]
    or ecx, [edx+0x10]
    jnz thumbnail_cutout_queue
    cmp DWORD PTR [edx+0x14], 0x3f800000
    jne thumbnail_cutout_before_queue_padded
    cmp DWORD PTR [edx+0x18], 0x3f800000
    jne thumbnail_cutout_queue
    mov eax, [edx+4]
    test eax, eax
    jz thumbnail_cutout_queue
    mov eax, [eax+4]
    test eax, eax
    jz thumbnail_cutout_queue
    push eax
    mov ecx, edi
    call 0x7dbbb0
    jmp thumbnail_cutout_queue
thumbnail_cutout_before_queue_padded:
.endif
    mov ecx, [esi]
    cmp DWORD PTR [ecx+8], 0x0580a2b6
    jne thumbnail_cutout_queue
    cmp DWORD PTR [edx+0x14], 0x3f580000
    jne thumbnail_cutout_queue
    cmp DWORD PTR [edx+0x18], 0x3f580000
    jne thumbnail_cutout_queue
    cmp DWORD PTR [0x11cecc8], 0
    je thumbnail_cutout_queue
    cmp DWORD PTR [0x11ceccc], 0
    je thumbnail_cutout_queue
    test edi, edi
    jz thumbnail_cutout_queue
    mov ecx, [ebp+0x0c]
    mov ecx, [ecx]
    cmp DWORD PTR [ecx+0x1c], 128
    jne thumbnail_cutout_queue
    cmp DWORD PTR [ecx+0x20], 128
    jne thumbnail_cutout_queue
    cmp DWORD PTR [ecx+0x14], 0x3f800000
    jne thumbnail_cutout_queue
    cmp DWORD PTR [ecx+0x18], 0x3f800000
    jne thumbnail_cutout_queue
    push eax
    mov ecx, edi
    call thumbnail_cutout_bind
    pop eax
thumbnail_cutout_queue:
    mov ecx, [ebp+0x10]
    push ecx
    push edi
    jmp 0xd5c9e9
.endif
