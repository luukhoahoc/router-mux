package quota

import (
	"context"
	"fmt"
	"sync"
	"time"
)

// snapshotTTL is how long a report counts as fresh. Past it, the report is still served, labelled stale.
const snapshotTTL = 60 * time.Second

// Each refresh attempt gets refreshTimeout; refreshRetries extra attempts follow when an attempt reports an error.
var (
	refreshTimeout = 10 * time.Second
	refreshRetries = 1
)

var store struct {
	sync.Mutex
	key        string
	rep        Report
	has        bool
	refreshing bool
}

// Snapshot returns the last report at once. It never waits for an upstream: when there is no report, when the targets
// changed or when the report is older than snapshotTTL, it starts one background refresh. Calls made while a refresh is
// running start nothing new. Chat requests never call this, so a slow or failing quota source cannot slow a chat.
func Snapshot(targets []Target) Report {
	key := fmt.Sprint(targets)
	store.Lock()
	defer store.Unlock()
	age := time.Since(store.rep.FetchedAt)
	if (!store.has || store.key != key || age > snapshotTTL) && !store.refreshing {
		store.refreshing = true
		go refresh(targets, key)
	}
	if !store.has {
		return Report{State: "none", Providers: []Entry{}}
	}
	rep := store.rep
	rep.State = "fresh"
	if age > snapshotTTL || store.key != key {
		rep.State = "stale"
	}
	return rep
}

func refresh(targets []Target, key string) {
	var rep Report
	for attempt := 0; attempt <= refreshRetries; attempt++ {
		ctx, cancel := context.WithTimeout(context.Background(), refreshTimeout)
		rep = Collect(ctx, targets)
		cancel()
		if !anyError(rep) {
			break
		}
	}
	store.Lock()
	defer store.Unlock()
	if store.has && store.key == key {
		rep = keepLastGood(store.rep, rep)
	}
	store.rep, store.key, store.has, store.refreshing = rep, key, true, false
}

// keepLastGood keeps the last good numbers of a provider whose new read failed, labelled stale. The 24 hour ledger
// counts are always current.
func keepLastGood(prev, cur Report) Report {
	old := map[string]Entry{}
	for _, e := range prev.Providers {
		old[e.Provider] = e
	}
	for i, e := range cur.Providers {
		o, ok := old[e.Provider]
		if !ok || !good(o.Status) || good(e.Status) {
			continue
		}
		o.Observed = e.Observed
		o.Freshness = "stale"
		o.Detail = fmt.Sprintf("latest read failed (%s: %s); numbers are from the read at %s", e.Status, e.Detail, o.ReadAt)
		cur.Providers[i] = o
	}
	return cur
}

func good(status string) bool { return status == "ok" || status == "limited" }

func anyError(rep Report) bool {
	for _, e := range rep.Providers {
		if e.Status == "error" {
			return true
		}
	}
	return false
}
