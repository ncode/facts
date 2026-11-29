package engine

import (
	"reflect"
	"strconv"
	"testing"
)

func TestFactTypeLabelMatchesRubyResolverMessages(t *testing.T) {
	tests := []struct {
		factType string
		want     string
	}{
		{factType: "", want: "Fact"},
		{factType: "external", want: "External"},
		{factType: "custom", want: "Custom"},
	}

	for _, tt := range tests {
		t.Run(tt.want, func(t *testing.T) {
			t.Parallel()

			if got := factTypeLabel(tt.factType); got != tt.want {
				t.Fatalf("factTypeLabel(%q) = %q, want %q", tt.factType, got, tt.want)
			}
		})
	}
}

func TestCollectFactsPreservesBorrowedBranchesAndRejectsCollisions(t *testing.T) {
	shared := map[string]any{"role": "worker"}
	source := map[string]any{"left": shared, "right": shared}
	facts := []ResolvedFact{
		{Name: "inventory", Value: source, Type: "external"},
		{Name: "inventory.left.port", Value: 443, Type: "external"},
		{Name: "inventory.left.role.invalid", Value: true, Type: "external"},
		{Name: "inventory.left.zone", Value: "test", Type: "external"},
	}
	want := map[string]any{"inventory": map[string]any{
		"left":  map[string]any{"role": "worker", "port": 443, "zone": "test"},
		"right": map[string]any{"role": "worker"},
	}}
	for range 2 {
		got, collisions := collectFacts(facts, false)
		if !reflect.DeepEqual(got, want) {
			t.Errorf("collection = %#v, want %#v", got, want)
		}
		if len(collisions) != 1 || collisions[0].Name != "inventory.left.role.invalid" {
			t.Errorf("collisions = %#v, want the child of a scalar", collisions)
		}
		if !reflect.DeepEqual(source, map[string]any{
			"left": map[string]any{"role": "worker"}, "right": map[string]any{"role": "worker"},
		}) {
			t.Fatalf("source was modified: %#v", source)
		}
	}
}

func BenchmarkCollectionDottedSiblings(b *testing.B) {
	for _, count := range []int{256, 1024, 4096} {
		b.Run(strconv.Itoa(count), func(b *testing.B) {
			facts := make([]ResolvedFact, 0, count+1)
			facts = append(facts, ResolvedFact{Name: "inventory", Value: map[string]any{"source": "fixture"}, Type: "external"})
			for i := range count {
				facts = append(facts, ResolvedFact{Name: "inventory.entry" + strconv.Itoa(i), Value: i, Type: "external"})
			}
			b.ReportAllocs()
			for b.Loop() {
				got := Collection(facts)
				if len(got["inventory"].(map[string]any)) != count+1 {
					b.Fatal("collection lost facts")
				}
			}
		})
	}
}
