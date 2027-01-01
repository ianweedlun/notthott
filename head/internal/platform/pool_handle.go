package platform

import (
	"sync/atomic"

	"github.com/jackc/pgx/v5/pgxpool"
)

var defaultPoolHandle atomic.Pointer[pgxpool.Pool]

// SetDefaultPool registers the process-default pgxpool handle for legacy callers without ctx. Stores only the pool handle, never dataset rows.
func SetDefaultPool(p *pgxpool.Pool) {
	defaultPoolHandle.Store(p)
}

// DefaultPool returns the process-default pgxpool handle (set by NewRouter or SetDefaultPool), or nil if none set.
func DefaultPool() *pgxpool.Pool {
	return defaultPoolHandle.Load()
}
