package engine

import (
	"context"
	"sync"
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
	for range 12 {
		runs.Go(func() {
			s := NewSessionContext(ctx)
			s.host = host
			s.statMountpoint("/fixture")
		})
	}
	timeout := time.After(3 * time.Second)
	for range cap(mountProbeSlots) {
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
