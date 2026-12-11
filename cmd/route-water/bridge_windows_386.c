#include <float.h>
#include <stdint.h>
#ifdef SIMS3UIHD_WATER_DEBUG
#include <windows.h>
#include "route_diagnostics.h"
#endif
#include "_cgo_export.h"

typedef uint8_t (__cdecl *stock_path_fn)(uint8_t **, uint8_t **, int, int,
                                        float, uint32_t *, uint32_t *, void *, void *);

typedef struct {
    uint32_t *begin;
    uint32_t *end;
    uint32_t *capacity;
} stock_path_vector;

typedef void (__thiscall *stock_append_point_fn)(stock_path_vector *, const uint32_t *);
typedef double (__cdecl *stock_edge_cost_fn)(int, int, uint32_t, uint32_t, uint8_t **, float, void *);

#ifdef SIMS3UIHD_WATER_DEBUG
static volatile LONG debug_stock;
static LARGE_INTEGER debug_frequency;

uint32_t WaterDebugModulePath(uint16_t *path, uint32_t capacity)
{
    HMODULE module;
    if (!GetModuleHandleExW(GET_MODULE_HANDLE_EX_FLAG_FROM_ADDRESS | GET_MODULE_HANDLE_EX_FLAG_UNCHANGED_REFCOUNT,
                            (const wchar_t *)&WaterDebugModulePath, &module)) {
        return 0;
    }
    return GetModuleFileNameW(module, (wchar_t *)path, capacity);
}

void WaterDebugConfigure(int mode)
{
    QueryPerformanceFrequency(&debug_frequency);
    InterlockedExchange(&debug_stock, mode);
}
#endif

__declspec(dllexport) uint8_t __cdecl StandWaterPath(
    uint8_t **grid, uint8_t **restrictions, int width, int height,
    float scale, uint32_t *start, uint32_t *goal, void *result, void *context)
{
    const uintptr_t *table = context ? *(const uintptr_t **)context : 0;
    int valid_context = !context || (table && table[0] == 0x66dcb0u &&
                                    table[1] == 0x66dc50u && table[2] == 0x66f430u);
    // Keep squared distances in the native 32-bit signed range and reject
    // scales that could make the float priorities nonfinite.
    const int supported = valid_context && grid && *grid && restrictions && *restrictions && start && goal &&
        !(width <= 0 || width > 32768 || height <= 0 || height > 32768 ||
        height > 20000000 / width || !(scale > 0.0f && scale <= FLT_MAX / (65536.0f * 20000000.0f)) ||
        start[0] >= (uint32_t)width || goal[0] >= (uint32_t)width ||
        start[1] >= (uint32_t)height || goal[1] >= (uint32_t)height);
    const stock_path_fn stock_path = (stock_path_fn)(uintptr_t)0x620560;
#ifdef SIMS3UIHD_WATER_DEBUG
    const uint32_t route_id = RouteDiagnosticID();
    const DWORD thread_id = GetCurrentThreadId();
    const int mode = supported ? (debug_stock != 0) : 2;
    uint32_t origin[2], destination[2];
    int endpoint_mask = -1;
    if (supported) {
        origin[0] = start[0];
        origin[1] = start[1];
        destination[0] = goal[0];
        destination[1] = goal[1];
        uint32_t a = origin[1] * (uint32_t)width + origin[0];
        uint32_t b = destination[1] * (uint32_t)width + destination[0];
        endpoint_mask = ((*grid)[a] != 0) | (((*grid)[b] != 0) << 1) |
                        (((*restrictions)[a] != 0) << 2) | (((*restrictions)[b] != 0) << 3);
    }
    const int64_t before = RouteDiagnosticTimedBegin(ROUTE_WATER);
    const uint8_t found = mode != 0
        ? stock_path(grid, restrictions, width, height, scale, start, goal, result, context)
        : GoRouteWaterPath(*grid, restrictions, width, height, scale, start, goal, result, context);
    const int64_t elapsed = RouteDiagnosticTimedEnd(ROUTE_WATER, before);
    if (elapsed >= 0) {
        const stock_path_vector *path = result;
        const int count = found && path ? (int)((path->end - path->begin) / 2) : 0;
        WaterDebugRecord(route_id, thread_id, mode, width, height, supported ? origin : NULL,
                         supported ? destination : NULL, endpoint_mask, scale, found, count,
                         before, elapsed, debug_frequency.QuadPart);
    }
    return found;
#else
    if (!supported)
        return stock_path(grid, restrictions, width, height, scale, start, goal, result, context);
    return GoRouteWaterPath(*grid, restrictions, width, height, scale, start, goal, result, context);
#endif
}

double WaterPathStockCost(int width, int height, uint32_t from, uint32_t to,
                          uint8_t **restrictions, float scale, void *context)
{
    stock_edge_cost_fn stock_cost = (stock_edge_cost_fn)(uintptr_t)0x61ffa0;
    return stock_cost(width, height, from, to, restrictions, scale, context);
}

void WaterPathPublish(void *result, const uint32_t *points, int count)
{
    stock_path_vector *path = result;
    path->end = path->begin;
    stock_append_point_fn append_point = (stock_append_point_fn)(uintptr_t)0x620450;
    for (int i = 0; i < count; ++i) {
        append_point(path, points + 2 * i);
    }
}
