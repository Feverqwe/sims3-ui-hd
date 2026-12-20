// The prepared loader gates native reads on the capture thread. Keep this
// callback free of FP/SIMD instructions and TLS runtime calls.
static __attribute__((used,noinline,target("general-regs-only"))) void LOCAL_CDECL observe_topology_word(
    unsigned offset, const uint32_t *base, uint32_t value)
{
    DWORD thread;
    __asm__ volatile ("movl %%fs:0x24,%0" : "=r"(thread));
    if (*(const volatile uint8_t *)(uintptr_t)neighbor_observer_enabled &&
            *(const volatile DWORD *)(uintptr_t)neighbor_observer_thread == thread)
        record_neighbor_dependency(neighbor_native_observation, (const volatile uint32_t *)((uintptr_t)base + offset), value);
}

#define TOPOLOGY_READ(arguments, observer) \
    "pushfl; pushal; movl %esp,%ebx; andl $-16,%esp; subl $4,%esp;" \
    arguments "call _" observer ";" \
    "movl %ebx,%esp; popal; popfl;"

static __attribute__((used)) uintptr_t conversion_parent_resume = 0x66a32d;
LOCAL_EXPORT __attribute__((naked,noinline)) void conversion_parent_probe(void)
{
    __asm__ volatile ("movl 8(%edi),%eax; movl %eax,8(%esi);"
        TOPOLOGY_READ("pushl 28(%ebx); pushl (%ebx); pushl $8;","observe_topology_word")
        "jmp *_conversion_parent_resume");
}

static __attribute__((used)) uintptr_t link_flags_resume = 0x66a055;
LOCAL_EXPORT __attribute__((naked,noinline)) void link_flags_probe(void)
{
    __asm__ volatile ("pushl %eax; movl 4(%eax),%eax;"
        TOPOLOGY_READ("pushl 28(%ebx); pushl 36(%ebx); pushl $4;","observe_topology_word")
        "leal 4(%esp),%esp; andb $3,%al; jmp *_link_flags_resume");
}

static __attribute__((used)) uintptr_t link_target_resume = 0x66a0f2;
LOCAL_EXPORT __attribute__((naked,noinline)) void link_target_probe(void)
{
    __asm__ volatile ("pushl %edx; movl 0x0c(%edx,%ecx,4),%edx;"
        TOPOLOGY_READ("pushl 20(%ebx); pushl 36(%ebx); movl 24(%ebx),%ecx;"
                      "leal 0x0c(,%ecx,4),%eax; pushl %eax;","observe_topology_word")
        "leal 4(%esp),%esp; shll $8,%ecx; jmp *_link_target_resume");
}

// Preserve the short-circuit order and expose only words the native comparison reads.
#define DIRECTION_TEST(offset) \
    "pushl %edx; movl " offset "(%ecx),%edx;" \
    TOPOLOGY_READ("pushl 20(%ebx); pushl 24(%ebx); pushl $" offset ";","observe_topology_word") \
    "cmpl %edx,%eax; popl %edx;"

static __attribute__((used)) uintptr_t direction_first_resume = 0x669fb7;
LOCAL_EXPORT __attribute__((naked,noinline)) void direction_first_probe(void)
{
    __asm__ volatile ("movl 4(%esp),%eax;" DIRECTION_TEST("0x0c") "jmp *_direction_first_resume");
}

static __attribute__((used)) uintptr_t direction_second_eq = 0x669fc3;
static __attribute__((used)) uintptr_t direction_second_ne = 0x669fcb;
LOCAL_EXPORT __attribute__((naked,noinline)) void direction_second_probe(void)
{
    __asm__ volatile (DIRECTION_TEST("0x10")
        "jne 1f; jmp *_direction_second_eq; 1: jmp *_direction_second_ne");
}

static __attribute__((used)) uintptr_t direction_third_eq = 0x669fd0;
static __attribute__((used)) uintptr_t direction_third_ne = 0x669fd8;
LOCAL_EXPORT __attribute__((naked,noinline)) void direction_third_probe(void)
{
    __asm__ volatile (DIRECTION_TEST("0x14")
        "jne 1f; jmp *_direction_third_eq; 1: jmp *_direction_third_ne");
}

static __attribute__((used)) uintptr_t direction_fourth_resume = 0x669fdd;
LOCAL_EXPORT __attribute__((naked,noinline)) void direction_fourth_probe(void)
{
    __asm__ volatile ("xorl %edx,%edx;" DIRECTION_TEST("0x18") "jmp *_direction_fourth_resume");
}

#undef TOPOLOGY_READ
#undef DIRECTION_TEST

static int check_neighbor_reads(void)
{
    static const uintptr_t sites[] = {0x66a327, 0x66a050, 0x66a0eb, 0x669fb0, 0x669fbe, 0x669fcb, 0x669fd8};
    static const uintptr_t callbacks[] = {
        (uintptr_t)conversion_parent_probe, (uintptr_t)link_flags_probe, (uintptr_t)link_target_probe,
        (uintptr_t)direction_first_probe, (uintptr_t)direction_second_probe,
        (uintptr_t)direction_third_probe, (uintptr_t)direction_fourth_probe,
    };
    const volatile uintptr_t *slots = (const void *)(uintptr_t)0x12c5050;
    for (unsigned index = 0; index < sizeof(sites) / sizeof(*sites); ++index)
        if (slots[index] != callbacks[index] ||
            !neighbor_transfer(sites[index], 0xe9, 0x12c4c00 + 0x40 * index))
            return 0;
    return 1;
}
