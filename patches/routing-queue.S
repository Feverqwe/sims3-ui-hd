.intel_syntax noprefix
.text

// thiscall: ECX is the open queue and the stack argument is an A* node.
.global route_insert
.global route_decrease
.extern stock_resize
.extern stock_same_bucket
.extern stock_remove
.extern stock_insert

route_insert:
    push ebx
    push esi
    push edi
    push ebp
    mov edi, ecx
    mov ebx, dword ptr [esp + 20]
    call bucket_index
    mov esi, eax
    xor ebp, ebp
    jmp insert

route_decrease:
    push ebx
    push esi
    push edi
    push ebp
    mov edi, ecx
    mov ebx, dword ptr [esp + 20]
    call bucket_index
    mov esi, eax
    mov eax, dword ptr [ebx + 0x34]
    cmp esi, eax
    jne move_buckets
    mov ecx, dword ptr [edi + 4]
    lea eax, [esi + esi * 2]
    lea ecx, [ecx + eax * 4]
    push ebx
    call stock_same_bucket
    jmp done

move_buckets:
    // A decrease within one original bucket kept equal-cost nodes before the
    // updated node. Crossing original buckets instead inserted before equals.
    xor ebp, ebp
    cmp esi, eax
    jge remove_old
    cmp esi, 16
    jb remove_old
    cmp esi, 4096
    jae remove_old
    mov edx, esi
    shr edx, 4
    shr eax, 4
    cmp eax, edx
    jne remove_old
    inc ebp
remove_old:
    push ebx
    mov ecx, edi
    call stock_remove

insert:
    mov dword ptr [ebx + 0x34], esi
    cmp esi, dword ptr [edi + 0x18]
    jle check_minimum
    push esi
    mov ecx, edi
    call stock_resize
check_minimum:
    mov eax, dword ptr [edi + 0x14]
    test eax, eax
    jl update_minimum
    cmp esi, eax
    jge find_bucket
update_minimum:
    mov dword ptr [edi + 0x14], esi
find_bucket:
    mov ecx, dword ptr [edi + 4]
    lea eax, [esi + esi * 2]
    lea ecx, [ecx + eax * 4]
    test ebp, ebp
    jnz insert_after_equal
    push ebx
    call stock_insert
    jmp done

insert_after_equal:
    mov eax, dword ptr [ecx + 4]
    mov edx, dword ptr [ecx + 8]
    movss xmm0, dword ptr [ebx + 0x24]
seek_previous:
    cmp eax, edx
    je at_start
    ucomiss xmm0, dword ptr [eax + 0x24]
    jae after_previous
    mov eax, dword ptr [eax + 0x38]
    jmp seek_previous
at_start:
    // The stock insertion path handles an empty bucket or insertion at its head.
    push ebx
    call stock_insert
    jmp done
after_previous:
    mov esi, dword ptr [eax + 0x3c]
    mov dword ptr [eax + 0x3c], ebx
    mov dword ptr [ebx + 0x38], eax
    mov dword ptr [ebx + 0x3c], esi
    cmp esi, edx
    je next_tail
    mov dword ptr [esi + 0x38], ebx
    jmp done
next_tail:
    mov dword ptr [ecx + 4], ebx

done:
    pop ebp
    pop edi
    pop esi
    pop ebx
    ret 4

// Retain the stock clamp, including the unordered/out-of-range conversion to
// INT_MIN. Split only positive original buckets below 256 into sixteenths.
bucket_index:
    movss xmm0, dword ptr [ebx + 0x24]
    cvttss2si eax, xmm0
    test eax, eax
    jle zero_bucket
    cmp eax, 256
    jae high_bucket
    mov eax, 0x41800000
    movd xmm1, eax
    mulss xmm0, xmm1
    cvttss2si eax, xmm0
    ret
high_bucket:
    cmp eax, 49999
    jle shift_high
    mov eax, 49999
shift_high:
    add eax, 3840
    ret
zero_bucket:
    xor eax, eax
    ret
