package facts

import (
	"context"
	"strconv"
	"testing"
)

func BenchmarkSnapshotReads(b *testing.B) {
	const count = 64
	rows := make([]any, count)
	for i := range rows {
		rows[i] = map[string]any{"name": "item-" + strconv.Itoa(i), "revision": i}
	}
	eng, err := New(WithFact("inventory", func(context.Context) (any, error) {
		return map[string]any{"count": count, "rows": rows}, nil
	}))
	if err != nil {
		b.Fatal(err)
	}
	snap, err := eng.Discover(b.Context(), "inventory")
	if err != nil {
		b.Fatal(err)
	}
	b.Run("scalar", func(b *testing.B) {
		b.ReportAllocs()
		for b.Loop() {
			got, err := snap.Value("inventory.count")
			if err != nil || got != count {
				b.Fatalf("count = %v, %v", got, err)
			}
		}
	})
	b.Run("subtree", func(b *testing.B) {
		b.ReportAllocs()
		for b.Loop() {
			got, err := snap.Value("inventory.rows")
			if err != nil || len(got.([]any)) != count {
				b.Fatalf("invalid rows: %v", err)
			}
		}
	})
	b.Run("tree", func(b *testing.B) {
		b.ReportAllocs()
		for b.Loop() {
			tree := snap.Tree()
			if tree["inventory"].(map[string]any)["count"] != count {
				b.Fatal("invalid inventory tree")
			}
		}
	})
	b.Run("typed-subtree", func(b *testing.B) {
		type row struct {
			Name     string
			Revision int
		}
		b.ReportAllocs()
		for b.Loop() {
			got, err := As[[]row](snap, "inventory.rows")
			if err != nil || len(got) != count || got[count-1].Revision != count-1 {
				b.Fatalf("invalid typed rows: %v", err)
			}
		}
	})
}
