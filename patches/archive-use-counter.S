/*
 * Update the ShadowedDBPF use counter without returning its old value.
 * The following compare still reads memory after the locked instruction.
 * Padding keeps both existing conditional branches at their original addresses.
 */
.section .acquire,"ax",@progbits
    .byte 0x66, 0x0f, 0x1f, 0x84, 0x00, 0x00, 0x00, 0x00, 0x00
    lock addl $2, (%edi)
    cmpl $2, (%edi)

.section .release,"ax",@progbits
    .byte 0x66, 0x0f, 0x1f, 0x84, 0x00, 0x00, 0x00, 0x00, 0x00
    lock subl $2, (%eax)
    cmpl $1, (%eax)
