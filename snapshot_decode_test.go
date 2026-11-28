package facts

import (
	"context"
	"encoding/json"
	"math"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

type decodeNull string

func (v *decodeNull) UnmarshalJSON(data []byte) error {
	*v = decodeNull(data)
	return nil
}

func TestAs_preservesExplicitNullAndExactDynamicNumbers(t *testing.T) {
	path := filepath.Join(t.TempDir(), "facts.conf")
	if err := os.WriteFile(path, []byte(`facts : { disable : ["packages"] }`), 0o600); err != nil {
		t.Fatal(err)
	}
	eng, err := New(WithConfigFile(path), WithFact("audit_decode", func(context.Context) (any, error) {
		return map[string]any{"values": []any{int64(9007199254740993), uint64(math.MaxUint64)}, "item": nil}, nil
	}))
	if err != nil {
		t.Fatal(err)
	}
	snap, err := eng.Discover(t.Context(), "audit_decode")
	if err != nil {
		t.Fatal(err)
	}
	if got, err := As[int](snap, "audit_decode.item"); got != 0 || err == nil || !strings.Contains(err.Error(), "null") {
		t.Errorf("null into int = %v, %v", got, err)
	}
	type bad struct {
		Item bool `json:"item"`
	}
	if got, err := As[bad](snap, "audit_decode"); got != (bad{}) || err == nil || !strings.Contains(err.Error(), "item") {
		t.Errorf("nested null into bool = %v, %v", got, err)
	}
	type good struct {
		Item     *int `json:"item"`
		Optional bool `json:"optional"`
		Values   []any
	}
	got, err := As[good](snap, "audit_decode")
	if err != nil || got.Item != nil || got.Optional || len(got.Values) != 2 ||
		got.Values[0] != json.Number("9007199254740993") || got.Values[1] != json.Number("18446744073709551615") {
		t.Errorf("dynamic values = %#v, %v", got, err)
	}
	if got, err := As[uint64](snap, "audit_decode.values.1"); err != nil || got != math.MaxUint64 {
		t.Errorf("unsigned value = %v, %v", got, err)
	}
	if got, err := As[decodeNull](snap, "audit_decode.item"); err != nil || got != "null" {
		t.Errorf("custom null handling = %q, %v", got, err)
	}
}
