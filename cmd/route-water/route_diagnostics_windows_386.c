//go:build routewaterdebug

#include <windows.h>
#include "route_diagnostics.h"
#include "_cgo_export.h"

static _Thread_local route_diagnostic_scope *current_route;
static volatile LONG route_ids;

typedef struct __attribute__((aligned(16))) {
    unsigned char bytes[512];
} route_diagnostic_fp;

static void save_fp(route_diagnostic_fp *state)
{
    __asm__ volatile ("fxsave %0" : "=m"(*state) : : "memory");
}

static void restore_fp(const route_diagnostic_fp *state)
{
    __asm__ volatile ("fxrstor %0" : : "m"(*state) : "memory", "xmm0", "xmm1", "xmm2", "xmm3",
        "xmm4", "xmm5", "xmm6", "xmm7", "st", "st(1)", "st(2)", "st(3)", "st(4)", "st(5)", "st(6)", "st(7)");
}

static int64_t clock_ticks(void)
{
    DWORD error = GetLastError();
    LARGE_INTEGER ticks;
    const int ok = QueryPerformanceCounter(&ticks);
    SetLastError(error);
    return ok ? ticks.QuadPart : 0;
}

void RouteDiagnosticBegin(route_diagnostic_scope *scope, uint32_t kind)
{
    route_diagnostic_fp fp;
    save_fp(&fp);
    *scope = (route_diagnostic_scope){
        .parent = current_route,
        .start = clock_ticks(),
        .id = (uint32_t)InterlockedIncrement(&route_ids),
        .kind = kind,
        .primary_failure = INT32_MIN,
        .manager_status = INT32_MIN,
    };
    current_route = scope;
    restore_fp(&fp);
}

static int32_t attached_segments(void *list)
{
    if (!list)
        return -1;
    const uintptr_t sentinel = (uintptr_t)list;
    uintptr_t node = *(const uintptr_t *)sentinel;
    int32_t count = 0;
    while (node && node != sentinel && count < 4096) {
        node = *(const uintptr_t *)node;
        ++count;
    }
    return node == sentinel ? count : -1;
}

void RouteDiagnosticEnd(route_diagnostic_scope *scope, int32_t status, void *segment_list)
{
    route_diagnostic_fp fp;
    save_fp(&fp);
    int64_t end = clock_ticks();
    current_route = scope->parent;
    if (scope->start && end >= scope->start) {
        DWORD error = GetLastError();
        LARGE_INTEGER frequency;
        if (QueryPerformanceFrequency(&frequency))
            RouteDiagnosticRecord(scope->id, scope->kind, status, attached_segments(segment_list),
                end - scope->start, scope->manager_ticks, frequency.QuadPart, scope->managers,
                scope->manager_status, scope->primary, scope->fallback, scope->primary_failure,
                scope->local, scope->region, scope->water, scope->filter,
                scope->local_ticks, scope->region_ticks, scope->water_ticks, scope->filter_ticks, &scope->native);
        SetLastError(error);
    }
    restore_fp(&fp);
}

void RouteDiagnosticManagerBegin(route_diagnostic_scope *scope)
{
    if (!current_route)
        RouteDiagnosticBegin(scope, ROUTE_MANAGER);
    else
        scope->kind = 0;
    ++current_route->managers;
    scope->manager_start = 0;
    if (current_route->manager_depth++ != 0)
        return;
    route_diagnostic_fp fp;
    save_fp(&fp);
    scope->manager_start = clock_ticks();
    restore_fp(&fp);
}

void RouteDiagnosticManagerEnd(route_diagnostic_scope *scope, int32_t status)
{
    route_diagnostic_fp fp;
    save_fp(&fp);
    int64_t end = clock_ticks();
    if (scope->manager_start && end >= scope->manager_start)
        current_route->manager_ticks += end - scope->manager_start;
    if (--current_route->manager_depth == 0)
        current_route->manager_status = status;
    restore_fp(&fp);
    if (scope->kind == ROUTE_MANAGER)
        RouteDiagnosticEnd(scope, status, NULL);
}

void RouteDiagnosticPhase(uint32_t phase, int32_t status)
{
    if (!current_route)
        return;
    switch (phase) {
    case ROUTE_PRIMARY: ++current_route->primary; break;
    case ROUTE_PRIMARY_FAILURE:
        current_route->primary_failure = status;
        break;
    case ROUTE_FALLBACK: ++current_route->fallback; break;
    case ROUTE_LOCAL: ++current_route->local; break;
    case ROUTE_REGION: ++current_route->region; break;
    case ROUTE_FILTER: ++current_route->filter; break;
    case ROUTE_WATER: ++current_route->water; break;
    case ROUTE_LOT_TRANSITION: ++current_route->native.lot_transitions; break;
    }
}

int64_t RouteDiagnosticTimedBegin(uint32_t phase)
{
    if (!current_route && phase != ROUTE_WATER)
        return 0;
    RouteDiagnosticPhase(phase, 0);
    route_diagnostic_fp fp;
    save_fp(&fp);
    const int64_t start = clock_ticks();
    restore_fp(&fp);
    return start;
}

int64_t RouteDiagnosticTimedEnd(uint32_t phase, int64_t start)
{
    if (!start)
        return -1;
    route_diagnostic_fp fp;
    save_fp(&fp);
    const int64_t end = clock_ticks();
    restore_fp(&fp);
    if (end < start)
        return -1;

    const int64_t elapsed = end - start;
    if (current_route) {
        switch (phase) {
        case ROUTE_LOCAL: current_route->local_ticks += elapsed; break;
        case ROUTE_REGION: current_route->region_ticks += elapsed; break;
        case ROUTE_WATER: current_route->water_ticks += elapsed; break;
        case ROUTE_FILTER: current_route->filter_ticks += elapsed; break;
        case ROUTE_LOT_TRANSITION: current_route->native.lot_transition_ticks += elapsed; break;
        }
    }
    return elapsed;
}

uint32_t RouteDiagnosticID(void)
{
    return current_route ? current_route->id : 0;
}

#define ROUTE_LOG __declspec(dllexport) __attribute__((thiscall))

typedef void *(__attribute__((thiscall)) *explicit_route_fn)(void *, int32_t *, const float *);
typedef void *(__attribute__((thiscall)) *implicit_route_fn)(void *, int32_t *);
typedef uint8_t (__attribute__((thiscall)) *manager_fn)(void *, void *, void *, void *, int32_t, int32_t,
    void *, void *, void *, uint32_t, uint32_t);
typedef int32_t (__attribute__((thiscall)) *primary_search_fn)(void *, void *, void *, const float *,
    float, void *, void *, void *, void *, uint32_t, int32_t, int32_t, int32_t);
typedef uint8_t (__attribute__((thiscall)) *lot_transition_fn)(void *, void *, void *, void *, float, void *, void *);

static void finish_native_route(route_diagnostic_scope *scope, void *route, const int32_t *result)
{
    RouteDiagnosticEnd(scope, result ? *result : INT32_MIN, result ? (uint8_t *)route + 0xe0 : NULL);
}

void *ROUTE_LOG RouteLogExplicit(void *route, int32_t *summary, const float *origin)
{
    DWORD caller_error = GetLastError();
    route_diagnostic_scope scope;
    RouteDiagnosticBegin(&scope, ROUTE_EXPLICIT);
    scope.native.active = 1;
    if (origin) {
        scope.native.has_origin = 1;
        __builtin_memcpy(scope.native.origin, origin, sizeof(scope.native.origin));
    }
    SetLastError(caller_error);
    void *result = ((explicit_route_fn)(uintptr_t)0x12c4500)(route, summary, origin);
    DWORD result_error = GetLastError();
    finish_native_route(&scope, route, result);
    SetLastError(result_error);
    return result;
}

void *ROUTE_LOG RouteLogImplicit(void *route, int32_t *summary)
{
    DWORD caller_error = GetLastError();
    route_diagnostic_scope scope;
    RouteDiagnosticBegin(&scope, ROUTE_IMPLICIT);
    scope.native.active = 1;
    SetLastError(caller_error);
    void *result = ((implicit_route_fn)(uintptr_t)0x12c4510)(route, summary);
    DWORD result_error = GetLastError();
    finish_native_route(&scope, route, result);
    SetLastError(result_error);
    return result;
}

uint8_t ROUTE_LOG RouteLogManager(void *manager, void *list, void *sources, void *targets,
    int32_t mode, int32_t synchronous, void *options, void *selected_source,
    void *selected_destination, uint32_t follower_low, uint32_t follower_high)
{
    DWORD caller_error = GetLastError();
    route_diagnostic_scope scope;
    RouteDiagnosticManagerBegin(&scope);
    if (scope.kind == ROUTE_MANAGER)
        scope.native.active = 1;
    route_native_metadata *native = &current_route->native;
    native->follower_low = follower_low;
    native->follower_high = follower_high;
    const void *const *source_range = sources;
    if (!native->has_origin && source_range && source_range[0] && source_range[0] != source_range[1]) {
        __builtin_memcpy(native->origin, source_range[0], sizeof(native->origin));
        native->has_origin = 1;
    }
    SetLastError(caller_error);
    uint8_t status = ((manager_fn)(uintptr_t)0x12c4520)(manager, list, sources, targets, mode,
        synchronous, options, selected_source, selected_destination, follower_low, follower_high);
    DWORD result_error = GetLastError();
    RouteDiagnosticManagerEnd(&scope, status);
    SetLastError(result_error);
    return status;
}

int32_t ROUTE_LOG RouteLogPrimary(void *router, void *output, void *sources, const float *destination,
    float score, void *destinations, void *result, void *source_metadata, void *goal_metadata,
    uint32_t flags, int32_t extra, int32_t distance, int32_t last)
{
    DWORD caller_error = GetLastError();
    RouteDiagnosticPhase(ROUTE_PRIMARY, 0);
    if (current_route && !current_route->native.has_primary && destination) {
        route_native_metadata *native = &current_route->native;
        native->has_primary = 1;
        native->primary_flags = flags;
        __builtin_memcpy(native->primary_target, destination, sizeof(native->primary_target));
    }
    SetLastError(caller_error);
    int32_t status = ((primary_search_fn)(uintptr_t)0x661b50)(router, output, sources,
        destination, score, destinations, result, source_metadata, goal_metadata, flags, extra, distance, last);
    if (status) {
        DWORD result_error = GetLastError();
        RouteDiagnosticPhase(ROUTE_PRIMARY_FAILURE, status);
        SetLastError(result_error);
    }
    return status;
}

int32_t ROUTE_LOG RouteLogFallback(void *router, void *output, void *sources, const float *destination,
    float score, void *destinations, void *result, void *source_metadata, void *goal_metadata,
    uint32_t flags, int32_t extra, int32_t distance, int32_t last)
{
    DWORD caller_error = GetLastError();
    RouteDiagnosticPhase(ROUTE_FALLBACK, 0);
    SetLastError(caller_error);
    return ((primary_search_fn)(uintptr_t)0x661b50)(router, output, sources, destination, score,
        destinations, result, source_metadata, goal_metadata, flags, extra, distance, last);
}

uint8_t ROUTE_LOG RouteLogLotTransition(void *searcher, void *context, void *sources, void *targets,
    float scale, void *result, void *extra)
{
    DWORD caller_error = GetLastError();
    int64_t start = RouteDiagnosticTimedBegin(ROUTE_LOT_TRANSITION);
    SetLastError(caller_error);
    uint8_t status = ((lot_transition_fn)(uintptr_t)0x61e500)(searcher, context, sources, targets, scale, result, extra);
    DWORD result_error = GetLastError();
    RouteDiagnosticTimedEnd(ROUTE_LOT_TRANSITION, start);
    SetLastError(result_error);
    return status;
}
