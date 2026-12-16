enum {
    neighbor_slot_count = 1u << 17,
    neighbor_max_reads = 48,
    neighbor_max_leaves = 24,
    neighbor_leaf_capacity = 1u << 19,
    neighbor_sample_slots = 4096,
    neighbor_sample_min_repeats = 32,
};

typedef struct { uint32_t words[11]; } neighbor_source;
typedef struct { uint32_t position, identity; } neighbor_leaf;
typedef struct { neighbor_source source; unsigned search; } neighbor_sample;

typedef struct {
    neighbor_source source;
    unsigned first;
    uint32_t turns;
    uint16_t points_capacity, directions_capacity;
    uint8_t count, directions, attempts, ready;
} neighbor_slot;

struct neighbor_capture {
    neighbor_slot *slot;
    const volatile uint32_t *addresses[neighbor_max_reads];
    uint32_t values[neighbor_max_reads];
    unsigned reads;
    int invalid, created;
};

static struct {
    neighbor_slot slots[neighbor_slot_count];
    neighbor_leaf leaves[neighbor_leaf_capacity];
} *neighbor_index;
static neighbor_sample *neighbor_samples;
static unsigned neighbor_sources, neighbor_leaf_end;
static unsigned neighbor_search, neighbor_samples_seen, neighbor_samples_repeated;
static int neighbor_sampling;

static int allocate_neighbor_samples(void)
{
    neighbor_samples = VirtualAlloc(NULL, sizeof(*neighbor_samples) * neighbor_sample_slots,
        MEM_RESERVE | MEM_COMMIT, PAGE_READWRITE);
    return neighbor_samples != NULL;
}

static __attribute__((noinline)) void allocate_neighbor_index(void)
{
    __attribute__((aligned(16))) unsigned char fp[512];
    __asm__ volatile ("fxsave %0" : "=m"(fp) : : "memory");
    const DWORD last_error = GetLastError();
    neighbor_index = VirtualAlloc(NULL, sizeof(*neighbor_index), MEM_RESERVE | MEM_COMMIT, PAGE_READWRITE);
    SetLastError(last_error);
    __asm__ volatile ("fxrstor %0" : : "m"(fp) : "memory",
        "xmm0", "xmm1", "xmm2", "xmm3", "xmm4", "xmm5", "xmm6", "xmm7",
        "st", "st(1)", "st(2)", "st(3)", "st(4)", "st(5)", "st(6)", "st(7)");
}

static void report_neighbor_storage(void)
{
    printf("inner_neighbor_storage samples=%u index=%u\n",
        (unsigned)(sizeof(*neighbor_samples) * neighbor_sample_slots),
        neighbor_index ? (unsigned)sizeof(*neighbor_index) : 0u);
}

static void reset_neighbor_index(void)
{
    if (neighbor_sources)
        memset(neighbor_index->slots, 0, sizeof(neighbor_index->slots));
    if (neighbor_search)
        memset(neighbor_samples, 0, sizeof(*neighbor_samples) * neighbor_sample_slots);
    neighbor_sources = neighbor_leaf_end = 0;
    neighbor_search = neighbor_samples_seen = neighbor_samples_repeated = 0;
    neighbor_sampling = 1;
}

static neighbor_source neighbor_source_cell(const local_parent_record *parent)
{
    local_cell cell;
    memcpy(&cell, parent, sizeof(cell));
    return (neighbor_source){{cell.fields[0], cell.fields[1], cell.fields[2], cell.fields[3],
        cell.fields[4], cell.fields[5], (uint8_t)cell.fields[6], cell.flags & 0x3ffu}};
}

static neighbor_source neighbor_source_for(const local_parent_record *parent)
{
    neighbor_source source = neighbor_source_cell(parent);
    const uint32_t *region = (const void *)(uintptr_t)source.words[0];
    if (region) {
        source.words[8] = region[1];
        source.words[9] = region[2];
        source.words[10] = region[0x50 / 4];
    } else {
        source.words[10] = UINT32_MAX;
    }
    return source;
}

static neighbor_slot *lookup_neighbor_slot(const neighbor_source *source)
{
    const uint32_t *words = source->words;
    uint32_t key = words[5] * UINT32_C(0x9e3779b1) + words[2] * UINT32_C(0x85ebca6b)
        + (words[6] | (words[7] << 8)) * UINT32_C(0xc2b2ae35);
    key ^= key >> 13;
    unsigned index = key >> (32 - 17);
    for (;;) {
        neighbor_slot *slot = &neighbor_index->slots[index];
        if (!slot->attempts || !memcmp(&slot->source, source, sizeof(*source)))
            return slot;
        index = (index + 1) & (neighbor_slot_count - 1);
    }
}

static void start_neighbor_search(void)
{
    ++neighbor_search;
    if (neighbor_samples_repeated >= neighbor_sample_min_repeats &&
        neighbor_samples_repeated >= neighbor_samples_seen / 8) {
        // The admitted request owns these tables until it leaves the manager.
        if (!neighbor_index)
            allocate_neighbor_index();
        if (!neighbor_index)
            neighbor_admitted = 0;
        neighbor_sampling = 0;
    }
    neighbor_samples_seen = neighbor_samples_repeated = 0;
}

static void sample_neighbor_source(const local_parent_record *parent, const local_frame *frame)
{
    if (!(parent->cell_data || parent->kind) || frame->temporary_points.begin != frame->temporary_points.end)
        return;

    // Admission counts repeated parent descriptors. Only capture and replay
    // read through the region pointer, while the writer phase is excluded.
    const neighbor_source source = neighbor_source_cell(parent);
    const uint32_t *words = source.words;
    uint32_t hash = words[0] * UINT32_C(0x9e3779b1) + words[2] * UINT32_C(0x85ebca6b)
        + words[5] * UINT32_C(0xc2b2ae35) + (words[6] | (words[7] << 8)) * UINT32_C(0x27d4eb2f);
    hash ^= hash >> 16;
    hash *= UINT32_C(0x85ebca6b);
    if (hash & 15u)
        return;

    neighbor_sample *entry = &neighbor_samples[(hash >> 4) & (neighbor_sample_slots - 1)];
    if (entry->search && !memcmp(&entry->source, &source, sizeof(source))) {
        if (entry->search == neighbor_search)
            return;
        ++neighbor_samples_repeated;
        entry->search = neighbor_search;
    } else {
        *entry = (neighbor_sample){source, neighbor_search};
    }
    ++neighbor_samples_seen;
}

static inline void record_neighbor_dependency(neighbor_capture *capture,
    const volatile uint32_t *address, uint32_t value)
{
    if (!capture || capture->invalid)
        return;

    for (unsigned index = 0; index < capture->reads; ++index) {
        if (capture->addresses[index] == address) {
            capture->invalid = capture->values[index] != value;
            return;
        }
    }
    if (capture->reads == neighbor_max_reads) {
        capture->invalid = 1;
        return;
    }
    capture->addresses[capture->reads] = address;
    capture->values[capture->reads++] = value;
}

static int neighbor_normal_float(uint32_t value)
{
    const uint32_t magnitude = value & 0x7fffffffu;
    return !magnitude || (magnitude >= 0x00800000u && magnitude < 0x7f800000u);
}

static inline void check_neighbor_coordinates(neighbor_capture *capture, const local_cell *cell)
{
    if (capture &&
        (!neighbor_normal_float(cell->fields[3]) || !neighbor_normal_float(cell->fields[4])))
        capture->invalid = 1;
}

#include "local_neighbor_reads.h"
