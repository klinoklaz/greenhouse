package cache

import (
	"math/bits"
	"slices"
	"sync"
	"sync/atomic"
	"time"

	"github.com/klinoklaz/greenhouse/config"
	"github.com/klinoklaz/greenhouse/util"
	"github.com/zeebo/xxh3"
)

// estimated total size in bytes, protected by dupLookup.mu
var totalSizeEst int

type lookup struct {
	table map[Hash][]*Entry
	mu    sync.Mutex
}

// (not concurrent safe, lock l.mu before use)
func (l *lookup) delete(e *Entry) (completely bool) {
	list, ok := l.table[e.digest]
	if !ok {
		return true
	}
	// is it possible same pointer can be
	// saved multiple times?
	del := []int{}
	for i, v := range list {
		if v == e {
			del = append(del, i)
		}
	}
	// can happen in concurrent delete?
	if len(del) == 0 {
		return true
	}
	for i := range slices.Backward(del) {
		list = slices.Delete(list, i, i+1)
	}
	if len(list) > 0 {
		l.table[e.digest] = list
		return false
	} else {
		delete(l.table, e.digest)
		return true
	}
}

// dupLookup is the lookup table
// that records unique body hashes for deduplication
var dupLookup = lookup{
	table: make(map[Hash][]*Entry),
}

type store struct {
	data      map[Hash]*Entry
	mu        sync.RWMutex
	hit, miss atomic.Uint64
	toEvict   chan util.Void

	evictionCnt      int
	lastEvict        time.Time
	lastEvictionCost time.Duration
}

// pool is the main cache pool
var pool = store{
	data:    make(map[Hash]*Entry),
	toEvict: make(chan util.Void, 1),
}

func evict() {
	type item struct {
		k Hash
		v *Entry
	}
	for range pool.toEvict {
		// shrink the pool size to a portion of capacity
		// to prevent constant triggering of eviction
		goal := config.Cache().Capacity * 4 / 5

		t := time.Now()
		pool.mu.Lock()
		dupLookup.mu.Lock()

		// the easy way: sort + traverse
		list := make([]item, 0, len(pool.data))
		for k, v := range pool.data {
			if v.admitted() {
				list = append(list, item{k: k, v: v})
			}
		}
		slices.SortFunc(list, func(a, b item) int {
			return a.v.cmp(b.v)
		})
		// the actual deletion
		for _, i := range list {
			// headers aren't shared,
			// gauranteed to be gc'ed
			totalSizeEst -= i.v.hSize()
			// bodies may be shared
			if dupLookup.delete(i.v) {
				totalSizeEst -= len(i.v.Body)
			}
			delete(pool.data, i.k)
			if !goal.Lt(totalSizeEst) {
				break
			}
		}
		// statisitics
		pool.evictionCnt++
		pool.lastEvict = t
		pool.lastEvictionCost = time.Since(t)

		pool.mu.Unlock()
		dupLookup.mu.Unlock()
	}
}

func init() {
	go evict()
	go advance()
}

const (
	Ok = iota
	Miss
	Wait
)

func afterFound(e *Entry) int8 {
	pool.hit.Add(1)
	e.hit.count()
	if e.admitted() {
		return Ok
	} else {
		return Wait
	}
}

func Get(key Hash) (e *Entry, state int8) {
	pool.mu.RLock()
	e = pool.data[key]
	// direct hit
	if e != nil {
		pool.mu.RUnlock()
		return e, afterFound(e)
	}
	pool.mu.RUnlock()
	// try again
	pool.mu.Lock()
	e = pool.data[key]
	// inited by someone else
	if e != nil {
		pool.mu.Unlock()
		return e, afterFound(e)
	}
	// first request
	e = newEntry()
	pool.data[key] = e
	pool.mu.Unlock()
	pool.miss.Add(1)
	return e, Miss
}

func Del(key Hash) {
	// avoid interleaving locks whenever possible
	pool.mu.RLock()
	e := pool.data[key]
	pool.mu.RUnlock()
	if e == nil || !e.admitted() {
		return
	}
	// delete lookup entry first
	// to prevent e.Body being reused
	dupLookup.mu.Lock()
	totalSizeEst -= e.hSize()
	if dupLookup.delete(e) {
		totalSizeEst -= len(e.Body)
	}
	dupLookup.mu.Unlock()
	// check again to ensure
	// idempotency in concurrent delete
	pool.mu.Lock()
	if pool.data[key] == e {
		delete(pool.data, key)
	}
	pool.mu.Unlock()
}

// Commit is called after a cache miss (which results in
// new Entry being created) to resolve any inconsistent state
func Commit(e *Entry, key Hash, admit bool) {
	if !admit {
		close(*e.ready.Load())
		pool.mu.Lock()
		delete(pool.data, key)
		pool.mu.Unlock()
		return
	}

	defer func() {
		// defered close assumes
		// channel waiters don't hold any lock
		close(*e.ready.Load())
		e.admit()
	}()
	var sharedBody bool

	dupLookup.mu.Lock()
	defer func() {
		totalSizeEst += e.hSize()
		if !sharedBody {
			totalSizeEst += len(e.Body)
		}
		// trigger eviction
		if config.Cache().Capacity.Lt(totalSizeEst) {
			select {
			case pool.toEvict <- util.VoidVal:
			default:
			}
		}
		dupLookup.mu.Unlock()
	}()
	// if body size is no bigger than pointer size,
	// it's not worth deduplicating by saving a copy of *Entry
	if len(e.Body) <= bits.UintSize/8 {
		return
	}
	e.digest = xxh3.Hash128(e.Body)
	list := dupLookup.table[e.digest]
	// merge duplication
	if len(list) > 0 {
		sharedBody = true
		// that's why defer e.ready broadcast
		e.Body = list[0].Body
	}
	dupLookup.table[e.digest] = append(list, e)
}
