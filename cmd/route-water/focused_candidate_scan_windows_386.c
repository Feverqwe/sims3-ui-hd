//go:build windows && 386 && cgo

#include <stddef.h>
#include <stdint.h>

#ifdef SIMS3UIHD_WATER_DEBUG
#include <windows.h>
static volatile LONG focused_scan_calls;
static volatile LONG focused_type_calls;
static volatile LONG focused_context_kind_calls;
#ifdef SIMS3UIHD_FOCUSED_FULL_MASK
static volatile LONG focused_full_mask_calls;

__declspec(dllexport) uint32_t __cdecl FocusedRouteFullMaskCalls(void)
{
    return (uint32_t)InterlockedCompareExchange(&focused_full_mask_calls, 0, 0);
}
#endif

__declspec(dllexport) uint32_t __cdecl FocusedRouteCandidateCalls(void)
{
    return (uint32_t)InterlockedCompareExchange(&focused_scan_calls, 0, 0);
}

__declspec(dllexport) uint32_t __cdecl FocusedRouteCandidateTypeCalls(void)
{
    return (uint32_t)InterlockedCompareExchange(&focused_type_calls, 0, 0);
}

__declspec(dllexport) uint32_t __cdecl FocusedRouteContextKindCalls(void)
{
    return (uint32_t)InterlockedCompareExchange(&focused_context_kind_calls, 0, 0);
}
#endif

#define ROUTE_THISCALL __attribute__((thiscall))

typedef struct {
    uint32_t table_padding[2];
    void *object;
    uint32_t reserved;
    uint32_t flags;
} route_candidate;

typedef struct {
    route_candidate *candidate;
    uint32_t selectors[2];
} route_candidate_entry;

typedef struct {
    int32_t kind;
    float score;
} route_candidate_score;

typedef uint64_t (ROUTE_THISCALL *candidate_id_fn)(void *);
typedef uint8_t (ROUTE_THISCALL *candidate_allowed_fn)(void *, uint32_t);
typedef uint8_t (ROUTE_THISCALL *candidate_excluded_fn)(void *);
typedef uint32_t (ROUTE_THISCALL *candidate_type_fn)(void *);
typedef int32_t (ROUTE_THISCALL *candidate_kind_fn)(void *, const uint32_t *, uint32_t);
typedef float (ROUTE_THISCALL *candidate_score_fn)(void *, const uint32_t *, uint32_t);

static void *const *candidate_methods(void *candidate)
{
    return *(void *const **)candidate;
}

static void *route_membership(const uint32_t *mode)
{
    // The stock movement getter loads this word. Its lookup then reads mode+0x28.
    const volatile uintptr_t *movement = (const void *)(uintptr_t)0x11d9128;
    return *movement && mode ? (void *)(uintptr_t)mode[0x28 / 4] : NULL;
}

typedef struct {
    uint32_t low, high;
} route_object_id;

typedef struct {
    uint32_t fields[0x38 / 4];
    const route_object_id *begin, *end;
} route_membership_list;

static int membership_contains(const route_membership_list *membership, uint64_t id)
{
    for (const route_object_id *entry = membership->begin; entry != membership->end; ++entry) {
        if (entry->low == (uint32_t)id && entry->high == (uint32_t)(id >> 32))
            return 1;
    }
    return 0;
}

static uint64_t candidate_id(void *object, int *stable)
{
    void *const *methods = candidate_methods(object);
    void *method = methods[0x84 / 4];
    void *receiver = object;
    if (method == (void *)(uintptr_t)0x6262d0)
        receiver = ((void **)object)[0xc / 4];
    if ((method == (void *)(uintptr_t)0x620cc0 || method == (void *)(uintptr_t)0x6262d0) &&
        receiver && candidate_methods(receiver)[0x7c / 4] == (void *)(uintptr_t)0x806fe0) {
        const uint32_t *words = receiver;
        *stable = 1;
        return (uint64_t)words[6] << 32 | words[5];
    }
    *stable = 0;
    return ((candidate_id_fn)method)(object);
}

static uint32_t candidate_type(void *candidate)
{
    return ((candidate_type_fn)candidate_methods(candidate)[3])(candidate);
}

static int candidate_allowed(void *object, uint32_t mode)
{
    candidate_allowed_fn allowed = (candidate_allowed_fn)candidate_methods(object)[0x60 / 4];
#ifdef SIMS3UIHD_FOCUSED_FULL_MASK
    // The Steam wrapper compares both decoded mask words against the object.
    // With both object words full, the comparison always succeeds.
    if (allowed == (candidate_allowed_fn)(uintptr_t)0x806f00) {
        const uint32_t *words = object;
        if ((words[6] & words[7]) == UINT32_MAX) {
#ifdef SIMS3UIHD_WATER_DEBUG
            InterlockedIncrement(&focused_full_mask_calls);
#endif
            return 1;
        }
    }
#endif
    return allowed(object, mode);
}

static int32_t candidate_context_kind(void *object, const uint32_t *mode, uint8_t flags)
{
    void *const *methods = candidate_methods(object);
    if (methods[2] != (void *)(uintptr_t)0x807090)
        return ((candidate_kind_fn)methods[2])(object, mode, flags);

#ifdef SIMS3UIHD_WATER_DEBUG
    InterlockedIncrement(&focused_context_kind_calls);
#endif
    if (mode) {
        const route_membership_list *membership = route_membership(mode);
        if (membership) {
            uint64_t id = ((candidate_id_fn)methods[0x7c / 4])(object);
            if (membership_contains(membership, id))
                return 0;
        }
        typedef uint8_t (ROUTE_THISCALL *has_permissions_fn)(void *);
        typedef uint8_t (ROUTE_THISCALL *check_permissions_fn)(void *, const uint32_t *);
        void **permissions = (void **)object + 0x20 / 4;
        if (*permissions && ((has_permissions_fn)(uintptr_t)0x946e70)(*permissions))
            return ((check_permissions_fn)(uintptr_t)0x946e90)(*permissions, mode) ? 6 : 0;
    }
    return ((const int8_t *)object)[0x34];
}

static int known_candidate_type(void *object, void **identity, uint32_t *type)
{
    const void *receiver = object;
    switch ((uintptr_t)candidate_methods(object)) {
    case 0xfeba98:
    case 0xfeb848:
    case 0xfebe38:
    case 0xfebd10:
    case 0x1020ae8:
        break;
    case 0xfeae08:
        *type = 10;
        if (((const uint8_t *)object)[0x48] != 0)
            *identity = NULL;
        else
            *identity = object;
        return 1;
    case 0xfebf90:
        // The outer mask always permits the query only when both words are full.
        if ((((const uint32_t *)object)[6] & ((const uint32_t *)object)[7]) != UINT32_MAX)
            return 0;
        receiver = ((void **)object)[0xc / 4];
        if (!receiver ||
            candidate_methods((void *)receiver)[3] != (void *)(uintptr_t)0x624450 ||
            candidate_methods((void *)receiver)[0x7c / 4] != (void *)(uintptr_t)0x806fe0)
            return 0;
        break;
    default:
        return 0;
    }
    *type = (uint32_t)(int32_t)((const int8_t *)receiver)[0x35];
    *identity = (void *)receiver;
    return 1;
}

static route_candidate_score score_candidate(const route_candidate *candidate, const uint32_t *mode)
{
    void *object = candidate->object;
    const int32_t kind = candidate_context_kind(object, mode, (uint8_t)candidate->flags);
    object = candidate->object;
    const float score = ((candidate_score_fn)candidate_methods(object)[1])(object, mode, (uint8_t)candidate->flags);
    return (route_candidate_score){kind, score};
}

static void merge_candidate_score(int32_t *kind, float *score, route_candidate_score candidate)
{
    if (*kind < candidate.kind)
        *kind = candidate.kind;
    if (candidate.score > *score)
        *score = candidate.score;
}

#ifdef _WIN32
__declspec(dllexport)
#endif
int32_t ROUTE_THISCALL FocusedRouteCandidateScan(const uintptr_t *collection, const uint32_t *defaults,
    const uint32_t *request, uint32_t selector, int32_t *kind, float *score)
{
#ifdef SIMS3UIHD_WATER_DEBUG
    InterlockedIncrement(&focused_scan_calls);
#endif
    typedef uint8_t (ROUTE_THISCALL *permission_fn)(void *, uint32_t, uint32_t, uint32_t);
    const float *blocked_score = (const float *)(uintptr_t)0x1158518;
    const int empty_list = (collection[2] & 1u) && collection[3] == 0;
    const uint32_t index = ((const uint32_t *)(uintptr_t)0xfede48)[selector];
    route_candidate_score preferred = {0, 0}, secondary = {0, 0};
    int have_preferred = 0, have_secondary = 0, allow_kind_two = 0, have_result = 0;
    *kind = 0;
    *score = 1.0f;
    if (!empty_list) {
        const uint32_t *mode = request ? (const void *)(uintptr_t)request[0x40 / 4] : NULL;
        void *membership = route_membership(mode);
        const uintptr_t storage = collection[2];
        const int list = (storage & 1u) != 0;
        const route_candidate_entry *entry = list ?
            (const void *)(storage & ~(uintptr_t)1) : (const void *)(collection + 2);
        const route_candidate_entry *end = entry + (list ? collection[3] : 1);
        const uint32_t mask = 1u << (index & 31);
        for (; entry != end; ++entry) {
            const route_candidate *candidate = entry->candidate;
            if (!candidate || !(entry->selectors[index >= 32] & mask))
                continue;
            void *object = candidate->object;
            uint64_t id = 0;
            int stable = 0;
            if (mode && object) {
                id = candidate_id(object, &stable);
                if (id == ((uint64_t)mode[3] << 32 | mode[2]))
                    continue;
            }
            object = candidate->object;
            if (object) {
                if (membership) {
                    if (!stable)
                        id = candidate_id(object, &stable);
                    if (membership_contains(membership, id))
                        continue;
                }
                object = candidate->object;
                if (!candidate_allowed(object, mode ? mode[0] : 0))
                    continue;
            }
            object = candidate->object;
            if (object) {
                if (((candidate_excluded_fn)candidate_methods(object)[0x28 / 4])(object))
                    continue;
                const uint32_t type = candidate_type(candidate->object);
                if (type == 22) {
                    preferred = score_candidate(candidate, mode);
                    have_result = have_preferred = 1;
                    continue;
                }
                if (type == 10) {
                    secondary = score_candidate(candidate, mode);
                    have_result = have_secondary = 1;
                    continue;
                }
                if (type == 31) {
                    allow_kind_two = have_result = 1;
                    continue;
                }
                if (request && (request[0x50 / 4] & 0x2000000u) && type == 30)
                    continue;
            }
            if (request && (request[0x50 / 4] & 0x80000u) && candidate->object &&
                (candidate_type(candidate->object) == 19 || candidate_type(candidate->object) == 24)) {
                *kind = 12;
                *score = *blocked_score;
                goto finish;
            }
            if (candidate->flags & 0x800u) {
                object = candidate->object;
                *kind = candidate_context_kind(object, mode, (uint8_t)candidate->flags);
                object = candidate->object;
                *score = ((candidate_score_fn)candidate_methods(object)[1])(object, mode, (uint8_t)candidate->flags);
                goto finish;
            }
            route_candidate_score value = score_candidate(candidate, mode);
            if (candidate->object && candidate_type(candidate->object) == 20 &&
                (!membership || !((permission_fn)(uintptr_t)0x81c880)(membership, 0x1004, 0, 0)))
                value = (route_candidate_score){1, 100000.0f};
            merge_candidate_score(kind, score, value);
            if (!(candidate->flags & 0x400u))
                have_result = 1;
        }
        if (have_result)
            goto finish;
    }
    *kind = defaults ? (int32_t)defaults[0x2c / 4] : 12;
    if (defaults)
        *score = (uint32_t)*kind < 2 || *kind == 13 ? *(const float *)(defaults + 0x30 / 4) : *blocked_score;
finish:
    if (have_preferred)
        merge_candidate_score(kind, score, preferred);
    else if (have_secondary)
        merge_candidate_score(kind, score, secondary);
    if (!allow_kind_two && *kind == 2)
        *kind = 0;
    if ((uint32_t)*kind >= 2 && *kind != 13)
        *score = *blocked_score;
    return *kind;
}

#ifdef _WIN32
__declspec(dllexport)
#endif
uint8_t ROUTE_THISCALL FocusedRouteCandidateHasType(const uintptr_t *collection,
    const uint32_t *request, uint32_t wanted_type)
{
#ifdef SIMS3UIHD_WATER_DEBUG
    InterlockedIncrement(&focused_type_calls);
#endif
    if ((collection[2] & 1u) && collection[3] == 0)
        return 0;

    const uint32_t *mode = request ? (const void *)(uintptr_t)request[0x40 / 4] : NULL;
    void *membership = route_membership(mode);
    const uintptr_t storage = collection[2];
    const int list = (storage & 1u) != 0;
    const route_candidate_entry *entry = list ?
        (const void *)(storage & ~(uintptr_t)1) : (const void *)(collection + 2);
    const route_candidate_entry *end = entry + (list ? collection[3] : 1);
    for (; entry != end; ++entry) {
        const route_candidate *candidate = entry->candidate;
        if (!candidate)
            continue;
        void *object = candidate->object;
        if (object) {
            void *identity;
            uint32_t type;
            if (known_candidate_type(object, &identity, &type)) {
                if (type == wanted_type && identity) {
                    if (!membership)
                        return 1;
                    const uint32_t *words = identity;
                    uint64_t id = (uint64_t)words[6] << 32 | words[5];
                    if (!membership_contains(membership, id))
                        return 1;
                }
                continue;
            }
            if (membership) {
                int stable;
                uint64_t id = candidate_id(object, &stable);
                if (membership_contains(membership, id))
                    continue;
            }
            object = candidate->object;
            if (!candidate_allowed(object, mode ? mode[0] : 0))
                continue;
        }
        object = candidate->object;
        if (object && !((candidate_excluded_fn)candidate_methods(object)[0x28 / 4])(object) &&
            candidate_type(candidate->object) == wanted_type)
            return 1;
    }
    return 0;
}
