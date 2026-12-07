package cache

import (
	"context"
	"errors"
	"math"
	"net/http"
	"sync/atomic"
	"time"

	"github.com/zeebo/xxh3"

	"github.com/klinoklaz/greenhouse/util"
)

var clock atomic.Uint32 // reduce sys time queries

func advance() {
	for {
		time.Sleep(time.Second)
		clock.Add(1)
	}
}

const (
	interval = 3600
	// EMA factor (24 periods, 1h/period)
	smoothing = 2. / (24 + 1)
)

// counter is the frequency counter
type counter struct {
	// 1-bit flag + 1-bit init mark + 30-bit timestamp + 32-bit EMA
	data atomic.Int64
	cnt  atomic.Uint32
}

func (c *counter) init() {
	t := clock.Load()
	c.data.Store(int64(t<<2)<<30 | 1<<62)
}

// update calculates the EMA for completed periods
func (c *counter) update() {
	data := c.data.Load()
	// first bit set means concurrent update
	if data < 0 {
		return
	}
	t := clock.Load()
	ts := uint32(data>>32) & (math.MaxUint32 >> 2)
	elapsed := t - ts
	// incomplete period
	if elapsed < interval {
		return
	}
	// this doesn't have ABA problem since the whole
	// value will change after successful update
	if !c.data.CompareAndSwap(data, data^(-1<<63)) {
		return
	}
	cnt := c.cnt.Load()
	var ema float64
	if data&(1<<62) == 1<<62 {
		ema = float64(cnt) // previous period not exist
	} else {
		ema = float64(uint32(data))
	}
	ema = smoothing*float64(cnt) + ema*(1-smoothing)
	// take care of empty periods, chronology:
	// last update -> cnt incr -> n empty periods -> now
	if n := elapsed / interval; n > 1 {
		ema *= math.Pow(1-smoothing, float64(n-1))
	}
	c.cnt.Add(^(cnt - 1)) // subtract old value
	c.data.Store((int64(t<<2) << 30) | int64(uint32(ema)))
}

func (c *counter) count() {
	c.update()
	c.cnt.Add(1)
}

// realtime calculates an estimated EMA at arbitrary point in time
func (c *counter) realtime() uint32 {
	data := c.data.Load()
	for {
		// should have used a mutex
		if data >= 0 &&
			c.data.CompareAndSwap(data, data^(-1<<63)) {
			break
		}
		time.Sleep(time.Microsecond)
		data = c.data.Load()
	}
	// ABA isn't a problem since nothing is updated
	defer c.data.Store(data)
	t := clock.Load()
	ts := uint32(data>>32) & (math.MaxUint32 >> 2)
	elapsed := t - ts
	if elapsed == 0 {
		return uint32(data)
	}
	n := elapsed / interval
	// calculate last full period EMA
	cnt := c.cnt.Load()
	var ema float64
	if data&(1<<62) == 1<<62 {
		if n < 1 {
			return cnt * interval / elapsed
		}
		ema = float64(cnt)
	} else {
		ema = float64(uint32(data))
	}
	// chronology:
	// last update -> cnt incr -> n empty periods
	// -> incomplete empty period -> now
	if n >= 1 {
		ema = smoothing*float64(cnt) + ema*(1-smoothing)
		ema *= math.Pow(1-smoothing, float64(n-1))
		cnt = 0
	}
	r := float64(elapsed%interval) / float64(interval)
	if r == 0 {
		return uint32(ema)
	}
	// apply Continuous Time-Weighted Decay:
	// realtime soomthing factor is
	// proportional to the constant one
	factor := 1 - math.Pow(1-smoothing, r)
	// cnt / r = full period estimation
	return uint32(float64(cnt)/r*factor + ema*(1-factor))
}

type Hash = xxh3.Uint128

type Entry struct {
	Body       []byte
	Header     http.Header
	StatusCode int

	ready  atomic.Pointer[chan util.Void]
	hit    counter
	digest Hash // Body hash, for deduplication
}

func newEntry() *Entry {
	e := &Entry{}
	e.hit.init()
	ch := make(chan util.Void)
	e.ready.Store(&ch)
	return e
}

// cmp defines ordering of entries in LFU eviction
// (not concurrent safe)
func (e *Entry) cmp(ee *Entry) int {
	return int(int64(e.hit.realtime()) - int64(ee.hit.realtime()))
}

// admitted can be used to determine if Entry
// is in a consistent state (safe to delete)
func (e *Entry) admitted() bool {
	return e.ready.Load() == nil
}

func (e *Entry) admit() {
	// gc the runtime hchan to save a little space
	// and also serves as a state flag
	e.ready.Store(nil)
}

// hSize returns estimated header byte size,
// this is usable only after entry admitted to pool
func (e *Entry) hSize() int {
	size := 0
	for k, vs := range e.Header {
		size += len(k)
		for _, v := range vs {
			size += len(v)
		}
	}
	return size
}

func (e *Entry) Wait(ctx context.Context) error {
	ready := e.ready.Load() // get a local copy
	if ready == nil {
		return nil
	}
	select {
	case <-*ready:
		return nil
	case <-ctx.Done():
		return errors.New("request cancelled while waiting for data")
	}
}
