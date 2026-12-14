#define WIN32_LEAN_AND_MEAN
#include <windows.h>
#include <stdint.h>
#include <string.h>

#define EXPORT __declspec(dllexport)
// The stock x86 member call uses ECX and six stack arguments. The second fastcall
// register is unused and leaves the stack layout identical.
typedef uint8_t (__fastcall *Search)(void *, void *, void *, void *, void *, float, void *, void *);

enum {
    GROUP_CAPACITY = 256,
    RETRY_FLAG = 0x00800000u,
    MIN_INSERTIONS = 8000,
    STOCK_BUDGET = 64000,
    QUEUE_STOCK = 0,
    QUEUE_WIDE = 1,
    QUEUE_PENDING = 2,
    QUEUE_DECLINED = 3,
};

typedef struct {
    uint32_t flags, target_x, target_z, floor, scale;
} Key;

typedef struct {
    Key key;
    int32_t value;
    int used;
} Entry;

typedef struct {
    int32_t wide, retries, first_previous, groups, matched, capped, anomalous;
} Counters;

typedef struct AdmissionScope {
    struct AdmissionScope *parent;
    Counters counts;
    int initialized;
    Entry group[GROUP_CAPACITY];
} AdmissionScope;

static Search original;
static int adaptive;
static __declspec(thread) AdmissionScope *current;

static uint32_t read_word(const void *p, size_t offset)
{
    uint32_t value;
    memcpy(&value, (const uint8_t *)p + offset, sizeof value);
    return value;
}

static void *read_pointer(const void *p, size_t offset)
{
    return (void *)(uintptr_t)read_word(p, offset);
}

static Entry *find_entry(Entry *table, size_t capacity, Key key, int create)
{
    const uint32_t words[] = {key.flags, key.target_x, key.target_z, key.floor, key.scale};
    uint32_t hash = 2166136261u;
    for (size_t i = 0; i < sizeof words / sizeof words[0]; ++i)
        hash = (hash ^ words[i]) * 16777619u;
    for (size_t i = 0; i < capacity; ++i) {
        Entry *entry = &table[(hash + i) & (capacity - 1)];
        if (!entry->used) {
            if (!create)
                return NULL;
            entry->key = key;
            entry->used = 1;
            return entry;
        }
        if (memcmp(&entry->key, &key, sizeof key) == 0)
            return entry;
    }
    return NULL;
}

EXPORT void QueueAdmissionBind(Search target, int use_wide)
{
    original = target;
    adaptive = use_wide;
}

EXPORT size_t QueueAdmissionScopeSize(void)
{
    return sizeof(AdmissionScope);
}

EXPORT void QueueAdmissionBegin(void *storage)
{
    AdmissionScope *scope = storage;
    memset(&scope->counts, 0, sizeof scope->counts);
    scope->initialized = 0;
    scope->parent = current;
    scope->counts.first_previous = -1;
    current = scope;
}

EXPORT const Counters *QueueAdmissionEnd(void *storage)
{
    AdmissionScope *scope = storage;
    if (scope != current)
        return NULL;
    current = scope->parent;
    return &scope->counts;
}

EXPORT uint8_t __fastcall QueueAdmissionSearch(void *searcher, void *unused, void *context, void *sources,
                                               void *targets, float scale, void *result, void *extra)
{
    AdmissionScope *scope = current;
    (void)unused;
    if (!scope || !context)
        return original(searcher, NULL, context, sources, targets, scale, result, extra);
    const uint32_t flags = read_word(context, 0x50);
    if (!(flags & RETRY_FLAG))
        return original(searcher, NULL, context, sources, targets, scale, result, extra);
    ++scope->counts.retries;
    if (!sources || !targets || extra || read_word(sources, 0x14) != 1)
        return original(searcher, NULL, context, sources, targets, scale, result, extra);
    void *link = read_pointer(sources, 8);
    if (!link || link == (uint8_t *)sources + 4 || !read_pointer(link, 0x10))
        return original(searcher, NULL, context, sources, targets, scale, result, extra);

    if (!scope->initialized) {
        memset(scope->group, 0, sizeof scope->group);
        scope->initialized = 1;
    }
    Key key = {flags, read_word(targets, 0), read_word(targets, 4), read_word(targets, 8), read_word(&scale, 0)};
    Entry *decision = find_entry(scope->group, GROUP_CAPACITY, key, 0);
    const int first = decision == NULL;
    if (first) {
        decision = find_entry(scope->group, GROUP_CAPACITY, key, 1);
        if (decision) {
            decision->value = 0;
            ++scope->counts.groups;
        }
    }

    uint8_t *queue = NULL;
    if (!first && decision->value) {
        queue = read_pointer(searcher, 0x18);
        if (queue && queue[0x1c] == QUEUE_STOCK)
            queue[0x1c] = QUEUE_PENDING;
        else {
            ++scope->counts.anomalous;
            queue = NULL;
        }
    }

    uint8_t status = 0;
    if (queue) {
        __try {
            status = original(searcher, NULL, context, sources, targets, scale, result, extra);
        }
        __finally {
            const uint8_t selected = queue[0x1c];
            queue[0x1c] = QUEUE_STOCK;
            if (!AbnormalTermination()) {
                scope->counts.wide += selected == QUEUE_WIDE;
                scope->counts.capped += selected == QUEUE_DECLINED;
                scope->counts.anomalous += queue != read_pointer(searcher, 0x18) || selected == QUEUE_PENDING;
            }
        }
    } else {
        status = original(searcher, NULL, context, sources, targets, scale, result, extra);
    }
    if (first && decision && status) {
        uint32_t inserted = read_word(searcher, 0x24);
        if (scope->counts.groups == 1)
            scope->counts.first_previous = (int32_t)inserted;
        if (inserted >= MIN_INSERTIONS && inserted <= STOCK_BUDGET) {
            decision->value = 1;
            ++scope->counts.matched;
        }
    }
    return status;
}

EXPORT void QueueAdmissionBudget(void *searcher, uint32_t budget)
{
    uint8_t *queue = read_pointer(searcher, 0x18);
    if (queue[0x1c] == QUEUE_PENDING)
        queue[0x1c] = budget == STOCK_BUDGET ? (adaptive ? QUEUE_WIDE : QUEUE_STOCK) : QUEUE_DECLINED;
}

typedef struct WarmFrame {
    struct WarmFrame *parent;
    int entered;
    AdmissionScope admission;
} WarmFrame;

static __declspec(thread) WarmFrame *warm_current;
static const Counters quiet_route = {0, 0, -1, 0, 0, 0, 0};

EXPORT void QueueWarmBind(Search target)
{
    QueueAdmissionBind(target, 1);
}

EXPORT size_t QueueWarmFrameSize(void)
{
    return sizeof(WarmFrame);
}

EXPORT void QueueWarmBegin(void *storage)
{
    WarmFrame *frame = storage;
    frame->parent = warm_current;
    frame->entered = 0;
    warm_current = frame;
}

EXPORT const Counters *QueueWarmEnd(void *storage)
{
    WarmFrame *frame = storage;
    if (frame != warm_current)
        return NULL;
    const Counters *counters = frame->entered ? QueueAdmissionEnd(&frame->admission) : &quiet_route;
    warm_current = frame->parent;
    return counters;
}

EXPORT uint8_t __fastcall QueueWarmRetry(void *searcher, void *unused, void *context, void *sources,
                                         void *targets, float scale, void *result, void *extra)
{
    WarmFrame *frame = warm_current;
    (void)unused;
    if (!frame)
        return original(searcher, NULL, context, sources, targets, scale, result, extra);
    if (!frame->entered) {
        QueueAdmissionBegin(&frame->admission);
        frame->entered = 1;
    }
    return QueueAdmissionSearch(searcher, NULL, context, sources, targets, scale, result, extra);
}
