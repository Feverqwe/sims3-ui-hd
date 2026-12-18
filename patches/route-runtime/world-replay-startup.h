#ifndef WORLD_REPLAY_STARTUP_H
#define WORLD_REPLAY_STARTUP_H

#include <limits.h>
#include <stdlib.h>
#include <windows.h>

#define REPLAY_STARTUP_SEALED LONG_MIN

/* The unpublished executable can track a stock writer without calling the DLL. */
static inline int ReplayStartupBegin(volatile LONG *writers)
{
    LONG observed = *writers;
    for (;;) {
        if (observed == REPLAY_STARTUP_SEALED)
            return 0;
        if (observed < 0 || observed == LONG_MAX)
            abort();
        LONG previous = InterlockedCompareExchange(writers, observed + 1, observed);
        if (previous == observed)
            return 1;
        observed = previous;
    }
}

static inline void ReplayStartupEnd(volatile LONG *writers)
{
    if (InterlockedExchangeAdd(writers, -1) <= 0)
        abort();
}

static inline int ReplayStartupTrySeal(volatile LONG *writers)
{
    LONG observed = *writers;
    if (observed == 0)
        observed = InterlockedCompareExchange(writers, REPLAY_STARTUP_SEALED, 0);
    return observed == 0 || observed == REPLAY_STARTUP_SEALED;
}

#endif
