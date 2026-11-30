package engine

import (
	"context"
	"strconv"
	"sync"
	"sync/atomic"
	"testing"
	"testing/synctest"
	"time"
)

type stalledMountHost struct {
	fakeHostOS
	probe func(string) (mountStat, bool)
}

func (h *stalledMountHost) statMountpoint(path string) (mountStat, bool) {
	return h.probe(path)
}

func TestMountCapacity_preservesIdentityAndContinuesAfterTimeout(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		release := make(chan struct{})
		defer close(release)
		host := &stalledMountHost{
			fakeHostOS: fakeHostOS{platform: "linux", files: map[string][]byte{
				"/proc/self/mounts": []byte("remote /offline nfs rw 0 0\nlocal /healthy ext4 rw 0 0\n"),
			}},
			probe: func(path string) (mountStat, bool) {
				if path == "/offline" {
					<-release
				}
				return mountStat{SizeBytes: 4096, AvailableBytes: 1024, UsedBytes: 3072}, true
			},
		}
		s := NewSessionContext(t.Context())
		s.host = host
		s.mountProbes = new(mountProbePool)
		mounts := rootMountpoint(s)
		if got := mounts["/offline"].(map[string]any); got["device"] != "remote" || got["size_bytes"] != nil || got["capacity"] != nil {
			t.Errorf("unavailable mount = %#v", got)
		}
		if got := mounts["/healthy"].(map[string]any); got["size_bytes"] != 4096 {
			t.Errorf("healthy mount = %#v", got)
		}
	})
}

func TestMountCapacity_keepsCollectedFactsOnCancellation(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		ctx, cancel := context.WithCancel(t.Context())
		defer cancel()
		release := make(chan struct{})
		defer close(release)
		host := &stalledMountHost{
			fakeHostOS: fakeHostOS{platform: "linux", files: map[string][]byte{
				"/proc/self/mounts": []byte("local /healthy ext4 rw 0 0\nremote /offline nfs rw 0 0\n"),
			}},
			probe: func(path string) (mountStat, bool) {
				if path == "/offline" {
					cancel()
					<-release
				}
				return mountStat{SizeBytes: 4096, AvailableBytes: 1024, UsedBytes: 3072}, true
			},
		}
		s := NewSessionContext(ctx)
		s.host = host
		s.mountProbes = new(mountProbePool)
		tree := Collection(buildPlannedCoreFacts(s, nil, coreQueryRoots([]string{"mountpoints"}), nil))
		mounts := tree["mountpoints"].(map[string]any)
		if ctx.Err() != context.Canceled ||
			mounts["/healthy"].(map[string]any)["size_bytes"] != 4096 ||
			mounts["/offline"].(map[string]any)["device"] != "remote" {
			t.Errorf("cancellation produced mounts %#v and error %v", mounts, ctx.Err())
		}
	})
}

func TestMountCapacity_boundsOutstandingProbesAcrossCancelledRuns(t *testing.T) {
	release := make(chan struct{})
	defer close(release)
	started := make(chan struct{}, 12)
	host := &stalledMountHost{probe: func(string) (mountStat, bool) {
		started <- struct{}{}
		<-release
		return mountStat{}, false
	}}
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	var runs sync.WaitGroup
	for i := range 12 {
		runs.Go(func() {
			s := NewSessionContext(ctx)
			s.host = host
			s.statMountpoint("/fixture/" + strconv.Itoa(i))
		})
	}
	timeout := time.After(3 * time.Second)
	for range mountProbeLimit {
		select {
		case <-started:
		case <-timeout:
			t.Fatal("mount probes did not start")
		}
	}
	cancel()
	done := make(chan struct{})
	go func() {
		runs.Wait()
		close(done)
	}()
	select {
	case <-done:
	case <-timeout:
		t.Fatal("discovery did not return after cancellation")
	}
	if len(started) != 0 {
		t.Errorf("started %d extra probes with every slot occupied", len(started))
	}
}

func TestMountCapacity_waitersShareLastSlot(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		var pool mountProbePool
		release := make(chan struct{})
		freeSlot := make(chan struct{})
		defer close(release)
		for i := range mountProbeLimit {
			block := release
			if i == 0 {
				block = freeSlot
			}
			pool.start(t.Context(), mountProbeKey{path: strconv.Itoa(i)}, func() mountProbeResult {
				<-block
				return mountProbeResult{}
			})
		}
		calls := make(chan *mountProbeCall, 2)
		for range 2 {
			go func() {
				calls <- pool.start(t.Context(), mountProbeKey{path: "/shared"}, func() mountProbeResult {
					<-release
					return mountProbeResult{}
				})
			}()
		}
		synctest.Wait()
		close(freeSlot)
		synctest.Wait()
		if len(calls) != 2 {
			t.Fatalf("joined calls = %d, want two", len(calls))
		}
		if first, second := <-calls, <-calls; first != second {
			t.Fatal("waiters started separate probes")
		}
	})
}

func TestMountCapacity_sharesPendingProbeAcrossDiscoveries(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		release := make(chan struct{})
		unblock := sync.OnceFunc(func() { close(release) })
		defer unblock()
		var stalledCalls atomic.Int32
		host := &stalledMountHost{probe: func(path string) (mountStat, bool) {
			if path == "/offline" {
				stalledCalls.Add(1)
				<-release
			}
			return mountStat{SizeBytes: 4096}, true
		}}
		var pool mountProbePool
		for range 3 {
			s := NewSessionContext(t.Context())
			s.host = host
			s.mountProbes = &pool
			if _, ok := s.statMountpoint("/offline"); ok {
				t.Fatal("stalled mount returned capacity")
			}
		}
		s := NewSessionContext(t.Context())
		s.host = host
		s.mountProbes = &pool
		if stats, ok := s.statMountpoint("/healthy"); !ok || stats.SizeBytes != 4096 {
			t.Error("stalled mount prevented healthy capacity discovery")
		}
		synctest.Wait()
		if calls := stalledCalls.Load(); calls != 1 {
			t.Errorf("stalled calls = %d, want one", calls)
		}
		unblock()
		synctest.Wait()
		if _, ok := s.statMountpoint("/offline"); !ok {
			t.Fatal("mount could not be probed after the stalled call returned")
		}
		if calls := stalledCalls.Load(); calls != 2 {
			t.Errorf("calls after recovery = %d, want two", calls)
		}
	})
}

type partialMountHost struct{ stalledMountHost }

func (*partialMountHost) cachedMountpointStats() map[string]mountStat {
	return map[string]mountStat{"/cached": {SizeBytes: 2048}}
}

func TestMountCapacity_fillsMissingBulkEntry(t *testing.T) {
	host := &partialMountHost{stalledMountHost{
		fakeHostOS: fakeHostOS{platform: "darwin", runOutputs: map[string]string{
			fakeRunKey("mount"): "/dev/a on /cached (apfs, local)\n/dev/b on /new (apfs, local)\n",
		}},
		probe: func(path string) (mountStat, bool) {
			if path != "/new" {
				t.Errorf("unexpected per-mount probe for %s", path)
			}
			return mountStat{SizeBytes: 4096}, true
		},
	}}
	s := NewSessionContext(t.Context())
	s.host = host
	mounts := rootMountpoint(s)
	for path, size := range map[string]int{"/cached": 2048, "/new": 4096} {
		m, ok := mounts[path].(map[string]any)
		if !ok || m["size_bytes"] != size {
			t.Errorf("mount %s = %#v, want %d bytes", path, m, size)
		}
	}
}
