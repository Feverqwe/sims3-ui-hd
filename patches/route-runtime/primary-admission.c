#define WIN32_LEAN_AND_MEAN
#include <windows.h>
#include <stdint.h>

#define EXPORT __declspec(dllexport)
typedef int (__fastcall *Region)(void*,void*,uint32_t,uint32_t,uint32_t,uint32_t,uint32_t,uint32_t,
                                uint32_t,uint32_t,uint32_t,uint32_t,uint32_t,uint32_t);
typedef enum { PRIMARY_PLANNER, FALLBACK_PLANNER, REGION } ScopeKind;
typedef struct Scope {
    const struct Scope *previous;
    ScopeKind kind;
    int admitted;
} Scope;

static __declspec(thread) const Scope *active;
static Region originalFirst, originalNext, originalPrimary, originalFallback;
static int enabled;

EXPORT void ConfigurePrimaryScopes(Region first,Region next,Region primary,Region fallback,int allow)
{
    originalFirst=first;
    originalNext=next;
    originalPrimary=primary;
    originalFallback=fallback;
    enabled=allow;
}

static const Scope *CurrentPlanner(void)
{
    const Scope *scope=active;
    while (scope && scope->kind==REGION)
        scope=scope->previous;
    return scope;
}

EXPORT int PrimaryScopeMatches(uint32_t localFlags)
{
    if (!active || active->kind!=REGION || !active->admitted)
        return 0;
    uint32_t expected=(uint32_t)active->admitted | 0x00010000u;
    // These local modes retain the extra candidate filter in the search context.
    return localFlags==expected ||
        (localFlags==0x22010000u && expected==0x20010000u) ||
        (localFlags==0x0201001fu && expected==0x0001001fu);
}

#define REGION_ARGS void *self, void *unused, uint32_t a1, uint32_t a2, uint32_t a3, uint32_t a4, \
    uint32_t a5, uint32_t a6, uint32_t a7, uint32_t a8, uint32_t flags, uint32_t a10, uint32_t a11, uint32_t a12
#define FORWARD_REGION self,unused,a1,a2,a3,a4,a5,a6,a7,a8,flags,a10,a11,a12

static int RunScope(Region original,ScopeKind kind,int admitted,REGION_ARGS)
{
    const Scope scope={active,kind,admitted};
    int result=0;
    active=&scope;
    __try {
        result=original(FORWARD_REGION);
    }
    __finally {
        active=scope.previous;
    }
    return result;
}

static int RegionAdmission(uint32_t flags,int first)
{
    const Scope *planner=CurrentPlanner();
    if (!planner || !planner->admitted)
        return 0;
    if (planner->kind==FALLBACK_PLANNER)
        return flags==0x0000001fu ? (int)flags : 0;
    if (first && (flags==0x08000000u || (enabled==2 && flags==0x20000000u)))
        return (int)flags;
    return 0;
}

EXPORT int __fastcall PrimaryFirstRegion(REGION_ARGS)
{
    return RunScope(originalFirst,REGION,RegionAdmission(flags,1),FORWARD_REGION);
}

EXPORT int __fastcall PrimaryNextRegion(REGION_ARGS)
{
    return RunScope(originalNext,REGION,RegionAdmission(flags,0),FORWARD_REGION);
}

EXPORT int __fastcall PrimaryPlannerScope(REGION_ARGS)
{
    return RunScope(originalPrimary,PRIMARY_PLANNER,enabled,FORWARD_REGION);
}

EXPORT int __fastcall FallbackPlannerScope(REGION_ARGS)
{
    return RunScope(originalFallback,FALLBACK_PLANNER,enabled==2,FORWARD_REGION);
}
