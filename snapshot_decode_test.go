package facts

import (
	"context"
	"encoding/json"
	"math"
	"os"
	"path/filepath"
	"slices"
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

type decodeArrayLength [1]int

func (v *decodeArrayLength) UnmarshalJSON(data []byte) error {
	var values []int
	if err := json.Unmarshal(data, &values); err != nil {
		return err
	}
	v[0] = len(values)
	return nil
}

func TestAs_requiresExactArrayDimensions(t *testing.T) {
	eng, err := New(WithFact("path", func(context.Context) (any, error) {
		return map[string]any{"values": []int{1, 2, 3}, "rows": [][]int{{1, 2}, {3}}, "empty": []int{}, "group": map[string]any{"items": []int{9}}}, nil
	}))
	if err != nil {
		t.Fatal(err)
	}
	snap, err := eng.Discover(t.Context(), "path")
	if err != nil {
		t.Fatal(err)
	}
	if got, err := As[[2]int](snap, "path.values"); err == nil || got != [2]int{} {
		t.Errorf("truncated decode = %v, %v", got, err)
	}
	if got, err := As[[4]int](snap, "path.values"); err == nil || got != [4]int{} {
		t.Errorf("padded decode = %v, %v", got, err)
	}
	if got, err := As[[3]int](snap, "path.values"); err != nil || got != [3]int{1, 2, 3} {
		t.Errorf("exact decode = %v, %v", got, err)
	}
	if _, err := As[[0]int](snap, "path.empty"); err != nil {
		t.Error(err)
	}
	if got, err := As[[]int](snap, "path.values"); err != nil || !slices.Equal(got, []int{1, 2, 3}) {
		t.Errorf("slice decode = %v, %v", got, err)
	}
	type record struct {
		Rows *[][2]int `json:"rows"`
	}
	if got, err := As[record](snap, "path"); err == nil || !strings.Contains(err.Error(), `$["rows"][1]`) || got.Rows != nil {
		t.Errorf("nested struct decode = %v, %v", got, err)
	}
	if got, err := As[map[string][2]int](snap, "path.group"); err == nil || !strings.Contains(err.Error(), `$["items"]`) || got != nil {
		t.Errorf("nested map decode = %v, %v", got, err)
	}
	if got, err := As[decodeArrayLength](snap, "path.values"); err != nil || got != (decodeArrayLength{3}) {
		t.Errorf("custom decode = %v, %v", got, err)
	}
}

type customRow []int

func (*customRow) MarshalJSON() ([]byte, error) { return []byte(`"encoded row"`), nil }

func TestAs_preservesAddressableRowMarshaler(t *testing.T) {
	eng, err := New(WithFact("path", func(context.Context) (any, error) { return [][1]customRow{{{1, 2}}}, nil }))
	if err != nil {
		t.Fatal(err)
	}
	snap, err := eng.Discover(t.Context(), "path")
	if err != nil {
		t.Fatal(err)
	}
	got, err := As[[][1]string](snap, "path")
	if err != nil || len(got) != 1 || got[0][0] != "encoded row" {
		t.Errorf("decoded rows = %#v, %v", got, err)
	}
}

type countingRow map[string]int

func (row countingRow) MarshalJSON() ([]byte, error) {
	row["calls"]++
	return json.Marshal(row["calls"])
}

func TestAs_keepsMixedRowMarshalingIsolated(t *testing.T) {
	eng, err := New(WithFact("rows", func(context.Context) (any, error) {
		return []map[string]any{{"plain": 7}, {"mixed": map[any]any{1: countingRow{}}}}, nil
	}))
	if err != nil {
		t.Fatal(err)
	}
	snap, err := eng.Discover(t.Context(), "rows")
	if err != nil {
		t.Fatal(err)
	}
	for range 2 {
		got, err := As[[]struct {
			Plain int
			Mixed map[string]int
		}](snap, "rows")
		if err != nil || len(got) != 2 || got[0].Plain != 7 || got[1].Mixed["1"] != 1 {
			t.Fatalf("decoded mixed rows = %#v, %v", got, err)
		}
	}
}
