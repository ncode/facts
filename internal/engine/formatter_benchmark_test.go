package engine

import (
	"strconv"
	"testing"
)

func BenchmarkFormatJSON(b *testing.B) {
	facts := []ResolvedFact{
		{Name: "os.name", Value: "Darwin"},
		{Name: "os.family", Value: "Darwin"},
		{Name: "os.architecture", Value: "arm64"},
		{Name: "processors.count", Value: 10},
		{Name: "processors.models", Value: []string{"Apple M4 Pro"}},
		{Name: "networking.hostname", Value: "host"},
	}
	projection := NewProjection(facts, false)

	b.ReportAllocs()
	for b.Loop() {
		if _, err := FormatJSON(projection); err != nil {
			b.Fatal(err)
		}
	}
}

func BenchmarkFormatJSONInventory(b *testing.B) {
	records := make([]any, 256)
	for i := range records {
		records[i] = map[string]any{"name": "package-" + strconv.Itoa(i), "version": "1.0", "installed": true}
	}
	for _, tc := range []struct {
		name  string
		value any
	}{
		{"packages-256", map[string]any{"native": records}},
		{"mixed-keys", []any{map[any]any{1: "first", "status": "ready"}}},
	} {
		b.Run(tc.name, func(b *testing.B) {
			p := NewProjection([]ResolvedFact{{Name: "inventory", Value: tc.value}}, false)
			p.Collection()
			b.ReportAllocs()
			for b.Loop() {
				if _, err := FormatJSON(p); err != nil {
					b.Fatal(err)
				}
			}
		})
	}
}

func BenchmarkFormatLegacy(b *testing.B) {
	facts := []ResolvedFact{
		{Name: "os.name", Value: "Darwin"},
		{Name: "os.family", Value: "Darwin"},
		{Name: "os.architecture", Value: "arm64"},
		{Name: "processors.count", Value: 10},
		{Name: "processors.models", Value: []string{"Apple M4 Pro"}},
		{Name: "networking.hostname", Value: "host"},
	}
	projection := NewProjection(facts, false)

	b.ReportAllocs()
	for b.Loop() {
		_ = FormatLegacy(projection)
	}
}

func BenchmarkFormatHOCON(b *testing.B) {
	facts := []ResolvedFact{
		{Name: "os.name", Value: "Darwin"},
		{Name: "os.family", Value: "Darwin"},
		{Name: "os.architecture", Value: "arm64"},
		{Name: "processors.count", Value: 10},
		{Name: "processors.models", Value: []string{"Apple M4 Pro"}},
		{Name: "networking.hostname", Value: "host"},
	}
	projection := NewProjection(facts, false)

	b.ReportAllocs()
	for b.Loop() {
		if _, err := FormatHOCON(projection); err != nil {
			b.Fatal(err)
		}
	}
}
