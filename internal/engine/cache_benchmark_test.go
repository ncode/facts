package engine

import "testing"

func BenchmarkNamedCacheHits(b *testing.B) {
	cache := NewFactCache(b.TempDir(), []FactTTL{{Fact: "networking", TTL: "1 hour"}}, nil, discardLog())
	facts := []ResolvedFact{
		{Name: "networking.hostname", Type: "core", Value: "node.example"},
		{Name: "networking.domain", Type: "core", Value: "example"},
		{Name: "networking.ip", Type: "core", Value: "192.0.2.10"},
	}
	if err := cache.applyNamedCache(b.Context(), facts, "", false, nil); err != nil {
		b.Fatal(err)
	}
	b.ReportAllocs()
	for b.Loop() {
		if err := cache.applyNamedCache(b.Context(), facts, "", false, nil); err != nil {
			b.Fatal(err)
		}
	}
}
