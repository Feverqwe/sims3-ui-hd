.intel_syntax noprefix
.text

# Assemble with as --32 -I patches. Link the measurement, hit dispatch and
# hit alignment sections at their unused or replaced Steam .text addresses.
.set stock_code, 0x401000
.set ALIGN_THUMB_HITS, 1
.set PACK_SCROLLBAR_HOOKS, 1
.include "native-scrollbar-sprites.inc"
