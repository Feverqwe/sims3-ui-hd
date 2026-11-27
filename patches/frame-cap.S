.intel_syntax noprefix
.code32
.text
.globl frame_cap
.include "frame-cap-symbols.S"

.equ frequency, frame_state
.equ interval,  frame_state + 4
.equ previous,  frame_state + 8
.equ timer,     frame_state + 16
.equ set_timer, frame_state + 20
.equ has_frame, frame_state + 24
.equ busy,      frame_state + 28

frame_cap:
    pushfd
    pushad
    lock bts dword ptr [busy], 0
    jc present
    sub esp, 16
    cmp dword ptr [interval], 0
    jne sample

    push esp
    call dword ptr [iat_frequency]
    test eax, eax
    jz release
    mov eax, [esp]
    test eax, eax
    jz release
    cmp dword ptr [esp + 4], 0
    jne release
    mov [frequency], eax
    xor edx, edx
    mov ecx, 120
    div ecx
    test edx, edx
    setnz dl
    movzx edx, dl
    add eax, edx
    mov [interval], eax

    push OFFSET FLAT:kernel_name
    call dword ptr [iat_module]
    test eax, eax
    jz sample
    mov ebx, eax
    push OFFSET FLAT:create_name
    push ebx
    call dword ptr [iat_proc]
    test eax, eax
    jz sample
    mov edi, eax
    push OFFSET FLAT:set_name
    push ebx
    call dword ptr [iat_proc]
    test eax, eax
    jz sample
    mov [set_timer], eax
    # SYNCHRONIZE | TIMER_MODIFY_STATE, high-resolution auto-reset timer.
    push 0x100002
    push 2
    push 0
    push 0
    call edi
    mov [timer], eax

sample:
    push esp
    call dword ptr [iat_counter]
    test eax, eax
    jz release
    cmp dword ptr [has_frame], 0
    je record
    mov eax, [esp]
    mov edx, [esp + 4]
    sub eax, [previous]
    sbb edx, [previous + 4]
    jne record
    mov ecx, [interval]
    sub ecx, eax
    jbe record

    mov ebx, [timer]
    test ebx, ebx
    jz coarse_wait
    # Leave the last 0.35 ms to the counter so timer wakeup latency does not
    # reduce the steady frame rate. Only that final part can spin.
    mov eax, 10000000
    mul ecx
    div dword ptr [frequency]
    sub eax, 3500
    jbe short_wait
    neg eax
    cdq
    mov [esp + 8], eax
    mov [esp + 12], edx
    lea eax, [esp + 8]
    push 0
    push 0
    push 0
    push 0
    push eax
    push ebx
    call dword ptr [set_timer]
    test eax, eax
    jz coarse_wait
    push 20
    push ebx
    call dword ptr [iat_wait]
    test eax, eax
    jz sample
coarse_wait:
    push 1
    call dword ptr [iat_sleep]
    jmp sample
short_wait:
    pause
    jmp sample

record:
    mov eax, [esp]
    mov edx, [esp + 4]
    mov [previous], eax
    mov [previous + 4], edx
    mov dword ptr [has_frame], 1
release:
    add esp, 16
    mov dword ptr [busy], 0
present:
    popad
    popfd
    mov eax, [ecx + 0x44]
    call eax
    jmp frame_resume

kernel_name: .asciz "kernel32.dll"
create_name: .asciz "CreateWaitableTimerExW"
set_name:    .asciz "SetWaitableTimer"
