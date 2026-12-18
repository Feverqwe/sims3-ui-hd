#include <windows.h>
#include <stdint.h>
#ifdef COLLISION_NATIVE_WRITER
#include <stdlib.h>
#include "admission-startup-writers.h"
#endif

#define EXPORT __declspec(dllexport)
#define READER UINT64_C(0x80000000)
#define WRITERS (READER - 1)
#define GENERATION UINT64_C(0x100000000)
#define GENERATION_MASK UINT64_C(0xffffffff00000000)

static uint64_t load(volatile LONG64 *state)
{
    return (uint64_t)InterlockedCompareExchange64(state, 0, 0);
}

static int replace(volatile LONG64 *state, uint64_t expected, uint64_t desired)
{
    return (uint64_t)InterlockedCompareExchange64(state, (LONG64)desired, (LONG64)expected) == expected;
}

EXPORT uint64_t CollisionReadStamp(volatile LONG64 *state)
{
    return load(state);
}

EXPORT int CollisionTryCommit(volatile LONG64 *state, uint64_t stamp)
{
    if ((stamp & ~GENERATION_MASK) || stamp == GENERATION_MASK)
        return 0;
    return replace(state, stamp, stamp | READER);
}

EXPORT int CollisionEndCommit(volatile LONG64 *state, uint64_t stamp)
{
    return replace(state, stamp | READER, stamp);
}

EXPORT int CollisionTryBeginWriter(volatile LONG64 *state)
{
    uint64_t observed = load(state);
    for (;;) {
        if (observed & READER)
            return 0;
        if ((observed & WRITERS) == WRITERS)
            return -1;
        uint64_t updated = observed + 1;
        if ((observed & GENERATION_MASK) != GENERATION_MASK)
            updated += GENERATION;
        if (replace(state, observed, updated))
            return 1;
        observed = load(state);
    }
}

EXPORT int CollisionEndWriter(volatile LONG64 *state)
{
    uint64_t observed = load(state);
    while (observed & WRITERS) {
        if (replace(state, observed, observed - 1))
            return 1;
        observed = load(state);
    }
    return 0;
}

#ifdef COLLISION_NATIVE_WRITER
/* ECX carries the stock this pointer. The two remaining stock arguments are on the stack. */
typedef uint8_t (__fastcall *CompositeUpdate)(void *, void *, uint32_t, uint32_t);

static void beginWriter(volatile LONG64 *state, HANDLE deferred)
{
    int registered;
    while ((registered = CollisionTryBeginWriter(state)) == 0) {
        if (deferred != NULL) {
            if (!SetEvent(deferred))
                abort();
            deferred = NULL;
        }
        if (!SwitchToThread())
            Sleep(1);
    }
    if (registered < 0)
        abort();
}

typedef uint8_t (__fastcall *OuterRemove)(void *, void *, uint32_t, uint32_t, uint32_t, uint32_t);

typedef struct OuterRemovalScope {
    volatile LONG64 *state;
    int registered;
} OuterRemovalScope;

static __declspec(thread) OuterRemovalScope *outerRemoval;

EXPORT int CollisionOuterRemoveBeginLocked(void)
{
    OuterRemovalScope *scope = outerRemoval;
    if (!scope)
        return 0;
    /* Called after acquiring the stock section, before its first mutation. */
    if (!scope->registered) {
        beginWriter(scope->state, NULL);
        scope->registered = 1;
    }
    return 1;
}

EXPORT uint8_t CollisionRunOuterRemove(volatile LONG64 *state, OuterRemove remove, void *owner,
                                      uint32_t key_low, uint32_t key_high, uint32_t lot_low, uint32_t lot_high)
{
    OuterRemovalScope *previous = outerRemoval;
    OuterRemovalScope scope = {state, 0};
    uint8_t result = 0;
    outerRemoval = &scope;
    __try {
        result = remove(owner, NULL, key_low, key_high, lot_low, lot_high);
    } __finally {
        outerRemoval = previous;
        if (scope.registered && !CollisionEndWriter(state))
            abort();
    }
    return result;
}

typedef int (__fastcall *OuterRemoveLock)(void *, void *, const void *);

typedef struct OuterHookBinding {
    volatile LONG64 *state;
    OuterRemove remove;
} OuterHookBinding;

/* Fixture installation is serialized before any stock caller can enter. */
static OuterHookBinding direct_outer, compound_outer, stock_replacement;
static OuterRemoveLock outer_stock_lock;
typedef void (__stdcall *ReplacementEnter)(void *);
static ReplacementEnter stock_replacement_enter;

static uint8_t __fastcall guardOuterRemove(void *owner, void *unused, uint32_t key_low, uint32_t key_high,
                                          uint32_t lot_low, uint32_t lot_high)
{
    (void)unused;
    return CollisionRunOuterRemove(direct_outer.state, direct_outer.remove, owner, key_low, key_high, lot_low, lot_high);
}

static uint8_t __fastcall guardCompoundRemove(void *owner, void *unused, uint32_t key_low, uint32_t key_high,
                                             uint32_t lot_low, uint32_t lot_high)
{
    (void)unused;
    return CollisionRunOuterRemove(compound_outer.state, compound_outer.remove, owner, key_low, key_high, lot_low, lot_high);
}

static int __fastcall guardOuterRemoveLock(void *section, void *unused, const void *timeout)
{
    (void)unused;
    int depth = outer_stock_lock(section, NULL, timeout);
    if (depth > 0 && !CollisionOuterRemoveBeginLocked())
        abort();
    return depth;
}

EXPORT void CollisionConfigureOuterHooks(volatile LONG64 *state, OuterRemove stock_remove, OuterRemoveLock stock_lock,
                                         int compound, OuterRemove *entry_hook, OuterRemoveLock *lock_hook)
{
    OuterHookBinding *binding = compound ? &compound_outer : &direct_outer;
    binding->state = state;
    binding->remove = stock_remove;
    outer_stock_lock = stock_lock;
    *entry_hook = compound ? guardCompoundRemove : guardOuterRemove;
    *lock_hook = guardOuterRemoveLock;
}

static uint8_t __fastcall guardStockReplacement(void *owner, void *unused, uint32_t first, uint32_t second,
                                               uint32_t third, uint32_t fourth)
{
    (void)unused;
    return CollisionRunOuterRemove(stock_replacement.state, stock_replacement.remove, owner, first, second, third, fourth);
}

static void __stdcall guardStockReplacementEnter(void *section)
{
    stock_replacement_enter(section);
    /* The handler exits without changing the scene when the owner is already active. */
    if (*((const unsigned char *)section - 0x10) == 0 && !CollisionOuterRemoveBeginLocked())
        abort();
}

EXPORT void CollisionConfigureStockReplacementHooks(volatile LONG64 *state, OuterRemove stock,
                                                     ReplacementEnter enter, OuterRemove *entry_hook,
                                                     ReplacementEnter *enter_hook)
{
    stock_replacement.state = state;
    stock_replacement.remove = stock;
    stock_replacement_enter = enter;
    *entry_hook = guardStockReplacement;
    *enter_hook = guardStockReplacementEnter;
}

static uint8_t runComposite(volatile LONG64 *state, CompositeUpdate update,
                            void *owner, uint32_t low, uint32_t high, HANDLE deferred)
{
    beginWriter(state, deferred);
    uint8_t result = 0;
    __try {
        result = update(owner, NULL, low, high);
    } __finally {
        if (!CollisionEndWriter(state))
            abort();
    }
    return result;
}

EXPORT uint8_t CollisionRunComposite(volatile LONG64 *state, CompositeUpdate update,
                                    void *owner, uint32_t low, uint32_t high)
{
    return runComposite(state, update, owner, low, high, NULL);
}

EXPORT uint8_t CollisionRunCompositeObserved(volatile LONG64 *state, CompositeUpdate update,
                                            void *owner, uint32_t low, uint32_t high, HANDLE deferred)
{
    return runComposite(state, update, owner, low, high, deferred);
}

typedef void (__fastcall *TerrainUpdate)(void *, void *);

static volatile LONG64 *scene_update_state;
static CompositeUpdate stock_notification;
static TerrainUpdate stock_terrain_update;
static __declspec(thread) unsigned scene_update_depth;

static void enter_scene_update(HANDLE deferred)
{
    if (scene_update_depth++ == 0)
        beginWriter(scene_update_state, deferred);
}

static void leave_scene_update(void)
{
    if (--scene_update_depth == 0 && !CollisionEndWriter(scene_update_state))
        abort();
}

static uint8_t __fastcall guard_notification(void *owner, void *unused, uint32_t message, uint32_t payload)
{
    (void)unused;
    enter_scene_update(NULL);
    uint8_t result = 0;
    __try {
        result = stock_notification(owner, NULL, message, payload);
    } __finally {
        leave_scene_update();
    }
    return result;
}

static void __fastcall guard_terrain_update(void *owner, void *unused)
{
    (void)unused;
    enter_scene_update(NULL);
    __try {
        stock_terrain_update(owner, NULL);
    } __finally {
        leave_scene_update();
    }
}

EXPORT void CollisionConfigureSceneUpdates(volatile LONG64 *state, CompositeUpdate notification,
    TerrainUpdate terrain_update, CompositeUpdate *notification_hook, TerrainUpdate *terrain_hook)
{
    scene_update_state = state;
    stock_notification = notification;
    stock_terrain_update = terrain_update;
    *notification_hook = guard_notification;
    *terrain_hook = guard_terrain_update;
}

typedef void (__cdecl *PendingLotUpdate)(void);

static PendingLotUpdate stock_pending_update;
static HANDLE pending_deferred;

static void __cdecl guard_pending_update(void)
{
    enter_scene_update(pending_deferred);
    __try {
        stock_pending_update();
    } __finally {
        leave_scene_update();
    }
}

EXPORT PendingLotUpdate CollisionConfigurePendingUpdate(volatile LONG64 *state, PendingLotUpdate original,
                                                        HANDLE deferred)
{
    scene_update_state = state;
    stock_pending_update = original;
    pending_deferred = deferred;
    return guard_pending_update;
}

typedef uint8_t (__fastcall *RouterObjectRemove)(void *, void *, uint32_t, uint32_t, void *);
typedef uint8_t (__fastcall *RouterIdRemove)(void *, void *, uint32_t, uint32_t, uint32_t, uint32_t);

EXPORT uint8_t CollisionRunRouterObjectRemove(volatile LONG64 *state, RouterObjectRemove remove,
    void *router, uint32_t low, uint32_t high, void *instance, HANDLE deferred)
{
    uint8_t result = 0;
    beginWriter(state, deferred);
    __try {
        result = remove(router, NULL, low, high, instance);
    } __finally {
        if (!CollisionEndWriter(state))
            abort();
    }
    return result;
}

EXPORT uint8_t CollisionRunRouterIdRemove(volatile LONG64 *state, RouterIdRemove remove,
    void *router, uint32_t low, uint32_t high, uint32_t object_low, uint32_t object_high, HANDLE deferred)
{
    uint8_t result = 0;
    beginWriter(state, deferred);
    __try {
        result = remove(router, NULL, low, high, object_low, object_high);
    } __finally {
        if (!CollisionEndWriter(state))
            abort();
    }
    return result;
}

/* Shared bindings for the two stock removal entry points. */
static volatile LONG64 *removal_state;
static RouterObjectRemove stock_object_remove;
static RouterIdRemove stock_id_remove;
static HANDLE removal_deferred;

static uint8_t __fastcall guardObjectRemove(void *router, void *unused, uint32_t low,
                                            uint32_t high, void *instance)
{
    (void)unused;
    return CollisionRunRouterObjectRemove(removal_state, stock_object_remove,
                                         router, low, high, instance, removal_deferred);
}

static uint8_t __fastcall guardIdRemove(void *router, void *unused, uint32_t low,
                                        uint32_t high, uint32_t object_low, uint32_t object_high)
{
    (void)unused;
    return CollisionRunRouterIdRemove(removal_state, stock_id_remove,
                                     router, low, high, object_low, object_high, removal_deferred);
}

EXPORT void CollisionConfigureRemovalHooks(volatile LONG64 *state, RouterIdRemove id_remove,
                                            RouterObjectRemove object_remove, HANDLE deferred,
                                            RouterIdRemove *id_hook, RouterObjectRemove *object_hook)
{
    removal_state = state;
    stock_id_remove = id_remove;
    stock_object_remove = object_remove;
    removal_deferred = deferred;
    *id_hook = guardIdRemove;
    *object_hook = guardObjectRemove;
}

EXPORT void CollisionRunPendingLotUpdate(volatile LONG64 *state, void (__cdecl *update)(void), HANDLE deferred)
{
    beginWriter(state, deferred);
    __try {
        update();
    } __finally {
        if (!CollisionEndWriter(state))
            abort();
    }
}

typedef void (__fastcall *WorldParcelUpdate)(void *, void *, float, const void *, uint32_t, void *);

static CompositeUpdate stock_parcel_load;
static WorldParcelUpdate stock_parcel_update;
static HANDLE parcel_load_deferred;
static HANDLE parcel_update_deferred;

static uint8_t __fastcall guard_parcel_load(void *world, void *unused, uint32_t archive, uint32_t config)
{
    (void)unused;
    uint8_t result = 0;
    enter_scene_update(parcel_load_deferred);
    __try {
        result = stock_parcel_load(world, NULL, archive, config);
    } __finally {
        leave_scene_update();
    }
    return result;
}

static void __fastcall guard_parcel_update(void *world, void *unused, float elapsed, const void *position,
                                          uint32_t options, void *context)
{
    (void)unused;
    enter_scene_update(parcel_update_deferred);
    __try {
        stock_parcel_update(world, NULL, elapsed, position, options, context);
    } __finally {
        leave_scene_update();
    }
}

EXPORT CompositeUpdate CollisionConfigureParcelLoad(volatile LONG64 *state, CompositeUpdate original, HANDLE deferred)
{
    scene_update_state = state;
    stock_parcel_load = original;
    parcel_load_deferred = deferred;
    return guard_parcel_load;
}

EXPORT WorldParcelUpdate CollisionConfigureParcelUpdate(volatile LONG64 *state, WorldParcelUpdate original, HANDLE deferred)
{
    scene_update_state = state;
    stock_parcel_update = original;
    parcel_update_deferred = deferred;
    return guard_parcel_update;
}

typedef void *(__fastcall *GridOwnerDestruction)(void *, void *, uint32_t);
static GridOwnerDestruction stock_grid_owner_destruction;
static HANDLE grid_owner_deferred;

static void *__fastcall guard_grid_owner_destruction(void *owner, void *unused, uint32_t flags)
{
    (void)unused;
    void *result = NULL;
    enter_scene_update(grid_owner_deferred);
    __try {
        result = stock_grid_owner_destruction(owner, NULL, flags);
    } __finally {
        leave_scene_update();
    }
    return result;
}

EXPORT GridOwnerDestruction CollisionConfigureGridOwnerDestruction(volatile LONG64 *state,
    GridOwnerDestruction original, HANDLE deferred)
{
    scene_update_state = state;
    stock_grid_owner_destruction = original;
    grid_owner_deferred = deferred;
    return guard_grid_owner_destruction;
}

typedef uint8_t (__fastcall *GridAdd)(void *, void *, uint32_t, uint32_t, void *, uint32_t);
static GridAdd stock_grid_add;
static TerrainUpdate stock_grid_clear;
static HANDLE grid_add_deferred;
static HANDLE grid_clear_deferred;

static uint8_t __fastcall guard_grid_add(void *router, void *unused, uint32_t low, uint32_t high,
                                        void *instance, uint32_t options)
{
    (void)unused;
    uint8_t result = 0;
    enter_scene_update(grid_add_deferred);
    __try {
        result = stock_grid_add(router, NULL, low, high, instance, options);
    } __finally {
        leave_scene_update();
    }
    return result;
}

static void __fastcall guard_grid_clear(void *router, void *unused)
{
    (void)unused;
    enter_scene_update(grid_clear_deferred);
    __try {
        stock_grid_clear(router, NULL);
    } __finally {
        leave_scene_update();
    }
}

EXPORT GridAdd CollisionConfigureGridAdd(volatile LONG64 *state, GridAdd original, HANDLE deferred)
{
    scene_update_state = state;
    stock_grid_add = original;
    grid_add_deferred = deferred;
    return guard_grid_add;
}

EXPORT TerrainUpdate CollisionConfigureGridClear(volatile LONG64 *state, TerrainUpdate original, HANDLE deferred)
{
    scene_update_state = state;
    stock_grid_clear = original;
    grid_clear_deferred = deferred;
    return guard_grid_clear;
}

typedef uint8_t (__fastcall *PolygonReplace)(void *, void *, void *, const void *, uint32_t);
static PolygonReplace stock_polygon_replace;
static OuterRemoveLock stock_polygon_lock;
static HANDLE polygon_deferred;
static __declspec(thread) int *polygon_registered;

static int __fastcall guard_polygon_lock(void *section, void *unused, const void *timeout)
{
    (void)unused;
    int depth = stock_polygon_lock(section, NULL, timeout);
    if (depth > 0 && polygon_registered && !*polygon_registered) {
        enter_scene_update(polygon_deferred);
        *polygon_registered = 1;
    }
    return depth;
}

static uint8_t __fastcall guard_polygon_replace(void *manager, void *unused, void *instance,
                                               const void *points, uint32_t options)
{
    (void)unused;
    int registered = 0;
    int *previous = polygon_registered;
    uint8_t result = 0;
    polygon_registered = &registered;
    __try {
        result = stock_polygon_replace(manager, NULL, instance, points, options);
    } __finally {
        polygon_registered = previous;
        if (registered)
            leave_scene_update();
    }
    return result;
}

EXPORT PolygonReplace CollisionConfigurePolygonReplace(volatile LONG64 *state, PolygonReplace original,
    OuterRemoveLock lock, HANDLE deferred, OuterRemoveLock *lock_hook)
{
    scene_update_state = state;
    stock_polygon_replace = original;
    stock_polygon_lock = lock;
    polygon_deferred = deferred;
    *lock_hook = guard_polygon_lock;
    return guard_polygon_replace;
}

EXPORT void CollisionRunWorldParcelUpdate(volatile LONG64 *state, WorldParcelUpdate update, void *world,
                                         float elapsed, const void *position, uint32_t options, void *context,
                                         HANDLE deferred)
{
    beginWriter(state, deferred);
    __try {
        update(world, NULL, elapsed, position, options, context);
    } __finally {
        if (!CollisionEndWriter(state))
            abort();
    }
}

typedef void (__fastcall *RouterReplacement)(void *, void *, void *);
static CompositeUpdate stock_world_load, stock_manager_remove, stock_archive_transition, stock_world_attach;
static RouterReplacement stock_router_replace, stock_router_dialog;

static uint8_t run_scene_composite(CompositeUpdate stock, void *owner, uint32_t first, uint32_t second)
{
    uint8_t result = 0;
    enter_scene_update(NULL);
    __try {
        result = stock(owner, NULL, first, second);
    } __finally {
        leave_scene_update();
    }
    return result;
}

static uint8_t __fastcall guard_world_load(void *owner, void *unused, uint32_t first, uint32_t second)
{
    (void)unused;
    return run_scene_composite(stock_world_load, owner, first, second);
}

static uint8_t __fastcall guard_manager_remove(void *owner, void *unused, uint32_t first, uint32_t second)
{
    (void)unused;
    return run_scene_composite(stock_manager_remove, owner, first, second);
}

static uint8_t __fastcall guard_archive_transition(void *owner, void *unused, uint32_t first, uint32_t second)
{
    (void)unused;
    return run_scene_composite(stock_archive_transition, owner, first, second);
}

static uint8_t __fastcall guard_world_attach(void *owner, void *unused, uint32_t first, uint32_t second)
{
    (void)unused;
    return run_scene_composite(stock_world_attach, owner, first, second);
}

static void run_router_replacement(RouterReplacement stock, void *owner, void *input)
{
    enter_scene_update(NULL);
    __try {
        stock(owner, NULL, input);
    } __finally {
        leave_scene_update();
    }
}

static void __fastcall guard_router_replace(void *owner, void *unused, void *input)
{
    (void)unused;
    run_router_replacement(stock_router_replace, owner, input);
}

static void __fastcall guard_router_dialog(void *owner, void *unused, void *input)
{
    (void)unused;
    run_router_replacement(stock_router_dialog, owner, input);
}

EXPORT void CollisionConfigureExecutableWriters(volatile LONG64 *state, const unsigned char *code, uintptr_t *slots)
{
    const unsigned char *stock[ADMISSION_WRITER_COUNT];
    for (unsigned i = 0; i < ADMISSION_WRITER_COUNT; ++i)
        stock[i] = code+i*ADMISSION_WRITER_STRIDE+ADMISSION_STOCK_OFFSET;

    CompositeUpdate notification;
    TerrainUpdate terrain;
    CollisionConfigureSceneUpdates(state, (CompositeUpdate)stock[ADMISSION_NOTIFY],
        (TerrainUpdate)stock[ADMISSION_TERRAIN], &notification, &terrain);
    slots[ADMISSION_NOTIFY] = (uintptr_t)notification;
    slots[ADMISSION_TERRAIN] = (uintptr_t)terrain;
    slots[ADMISSION_PENDING] = (uintptr_t)CollisionConfigurePendingUpdate(
        state, (PendingLotUpdate)stock[ADMISSION_PENDING], NULL);
    slots[ADMISSION_PARCEL_LOAD] = (uintptr_t)CollisionConfigureParcelLoad(
        state, (CompositeUpdate)stock[ADMISSION_PARCEL_LOAD], NULL);
    slots[ADMISSION_PARCEL_ADVANCE] = (uintptr_t)CollisionConfigureParcelUpdate(
        state, (WorldParcelUpdate)stock[ADMISSION_PARCEL_ADVANCE], NULL);
    slots[ADMISSION_GRID_ADD] = (uintptr_t)CollisionConfigureGridAdd(state, (GridAdd)stock[ADMISSION_GRID_ADD], NULL);
    slots[ADMISSION_GRID_CLEAR] = (uintptr_t)CollisionConfigureGridClear(state, (TerrainUpdate)stock[ADMISSION_GRID_CLEAR], NULL);
    slots[ADMISSION_GRID_OWNER] = (uintptr_t)CollisionConfigureGridOwnerDestruction(
        state, (GridOwnerDestruction)stock[ADMISSION_GRID_OWNER], NULL);

    RouterIdRemove remove_id;
    RouterObjectRemove remove_object;
    CollisionConfigureRemovalHooks(state, (RouterIdRemove)stock[ADMISSION_REMOVE_ID],
        (RouterObjectRemove)stock[ADMISSION_REMOVE_OBJECT], NULL, &remove_id, &remove_object);
    slots[ADMISSION_REMOVE_ID] = (uintptr_t)remove_id;
    slots[ADMISSION_REMOVE_OBJECT] = (uintptr_t)remove_object;

    OuterRemove outer;
    OuterRemoveLock lock;
    CollisionConfigureOuterHooks(state, (OuterRemove)stock[ADMISSION_REMOVE_OUTER],
        (OuterRemoveLock)stock[ADMISSION_OUTER_LOCK], 0, &outer, &lock);
    slots[ADMISSION_REMOVE_OUTER] = (uintptr_t)outer;
    slots[ADMISSION_OUTER_LOCK] = (uintptr_t)lock;
    CollisionConfigureOuterHooks(state, (OuterRemove)stock[ADMISSION_REMOVE_COMPOUND],
        (OuterRemoveLock)stock[ADMISSION_COMPOUND_LOCK], 1, &outer, &lock);
    slots[ADMISSION_REMOVE_COMPOUND] = (uintptr_t)outer;
    slots[ADMISSION_COMPOUND_LOCK] = (uintptr_t)lock;

    ReplacementEnter editor_lock;
    CollisionConfigureStockReplacementHooks(state, (OuterRemove)stock[ADMISSION_REPLACE_EDITOR],
        (ReplacementEnter)stock[ADMISSION_EDITOR_LOCK], &outer, &editor_lock);
    slots[ADMISSION_REPLACE_EDITOR] = (uintptr_t)outer;
    slots[ADMISSION_EDITOR_LOCK] = (uintptr_t)editor_lock;
    slots[ADMISSION_POLYGON] = (uintptr_t)CollisionConfigurePolygonReplace(state,
        (PolygonReplace)stock[ADMISSION_POLYGON], (OuterRemoveLock)stock[ADMISSION_POLYGON_LOCK], NULL, &lock);
    slots[ADMISSION_POLYGON_LOCK] = (uintptr_t)lock;

    stock_world_load = (CompositeUpdate)stock[ADMISSION_WORLD_LOAD];
    stock_manager_remove = (CompositeUpdate)stock[ADMISSION_MANAGER_REMOVE];
    stock_router_replace = (RouterReplacement)stock[ADMISSION_ROUTER_REPLACE];
    stock_router_dialog = (RouterReplacement)stock[ADMISSION_ROUTER_DIALOG];
    stock_archive_transition = (CompositeUpdate)stock[ADMISSION_ARCHIVE_TRANSITION];
    stock_world_attach = (CompositeUpdate)stock[ADMISSION_WORLD_ATTACH];
    slots[ADMISSION_WORLD_LOAD] = (uintptr_t)guard_world_load;
    slots[ADMISSION_MANAGER_REMOVE] = (uintptr_t)guard_manager_remove;
    slots[ADMISSION_ROUTER_REPLACE] = (uintptr_t)guard_router_replace;
    slots[ADMISSION_ROUTER_DIALOG] = (uintptr_t)guard_router_dialog;
    slots[ADMISSION_ARCHIVE_TRANSITION] = (uintptr_t)guard_archive_transition;
    slots[ADMISSION_WORLD_ATTACH] = (uintptr_t)guard_world_attach;
}
#endif
