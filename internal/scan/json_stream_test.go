package scan

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"reflect"
	"testing"
	"time"
)

type streamInner struct {
	Name  string            `json:"name"`
	Tags  []string          `json:"tags,omitempty"`
	Extra map[string]any    `json:"extra,omitempty"`
	Attrs map[string]string `json:"attrs"`
}

type streamEmbedded struct{ Shared string }

type streamWithEmbedded struct {
	streamEmbedded
	Value int
}

type streamWithString struct {
	Count int `json:"count,string"`
}

type streamPointerMarshaler struct{ Value int }

func (m *streamPointerMarshaler) MarshalJSON() ([]byte, error) {
	return []byte(`{"pointer":` + string(rune('0'+m.Value)) + `}`), nil
}

type streamText string

func (s streamText) MarshalText() ([]byte, error) { return []byte("text:" + string(s)), nil }

type streamDocument struct {
	SchemaVersion int                      `json:"schemaVersion"`
	Items         []streamInner            `json:"items"`
	Empty         []streamInner            `json:"empty"`
	Nil           []streamInner            `json:"nil"`
	OmittedNil    []streamInner            `json:"omittedNil,omitempty"`
	Pointer       *streamInner             `json:"pointer"`
	NilPointer    *streamInner             `json:"nilPointer"`
	Interface     any                      `json:"interface"`
	Time          time.Time                `json:"time"`
	Raw           json.RawMessage          `json:"raw"`
	Bytes         []byte                   `json:"bytes"`
	Array         [2]int                   `json:"array"`
	Ints          []int                    `json:"ints"`
	Nested        struct{ A, B string }    `json:"nested"`
	EmptyNested   struct{}                 `json:"emptyNested"`
	Markers       []streamPointerMarshaler `json:"markers"`
	Text          streamText               `json:"text"`
	TextKeys      map[string]streamText    `json:"textKeys"`
	Embedded      streamWithEmbedded       `json:"embedded"`
	Stringly      streamWithString         `json:"stringly"`
	Escapes       string                   `json:"escapes"`
	Float         float64                  `json:"float"`
	skipped       string
	Dash          string `json:"-"`
	Renamed       string `json:"renamed,omitempty"`
}

func streamTestValues() map[string]any {
	document := streamDocument{
		SchemaVersion: 7,
		Items: []streamInner{
			{Name: "one", Tags: []string{"a", "b"}, Extra: map[string]any{"z": 1, "a": []int{1, 2}}, Attrs: map[string]string{"k": "v"}},
			{Name: "<two> &   \"quoted\""},
		},
		Empty:     []streamInner{},
		Pointer:   &streamInner{Name: "ptr", Tags: []string{}},
		Interface: []any{1, "x", nil, map[string]any{}},
		Time:      time.Date(2026, 1, 2, 3, 4, 5, 6, time.UTC),
		Raw:       json.RawMessage(`{"a":[1,2,{}],"b":"<"}`),
		Bytes:     []byte("hello"),
		Array:     [2]int{3, 4},
		Ints:      []int{},
		Markers:   []streamPointerMarshaler{{Value: 1}, {Value: 2}},
		Text:      "t",
		TextKeys:  map[string]streamText{"k": "v"},
		Embedded:  streamWithEmbedded{streamEmbedded{"s"}, 3},
		Stringly:  streamWithString{Count: 9},
		Escapes:   "line\nbreak\t<>&",
		Float:     1.5e21,
		skipped:   "hidden",
		Dash:      "never",
		Renamed:   "yes",
	}
	values := map[string]any{
		"document":         document,
		"document pointer": &document,
		"nil":              nil,
		"nil slice":        []int(nil),
		"empty slice":      []string{},
		"slice of any":     []any{document.Items, nil, "x"},
		"map":              map[string]any{"b": []int{1}, "a": document.Items},
		"scalar":           "text",
		"top-level bytes":  []byte("abc"),
		"typed nil ptr":    (*streamInner)(nil),
	}
	return values
}

func TestWriteCompactJSONMatchesMarshal(t *testing.T) {
	for name, value := range streamTestValues() {
		t.Run(name, func(t *testing.T) {
			want, err := json.Marshal(value)
			if err != nil {
				t.Fatal(err)
			}
			var got bytes.Buffer
			if err := writeCompactJSON(&got, value); err != nil {
				t.Fatal(err)
			}
			if !bytes.Equal(got.Bytes(), want) {
				t.Fatalf("output differs\n got: %s\nwant: %s", got.Bytes(), want)
			}
		})
	}
}

func TestWriteJSONMatchesMarshalIndent(t *testing.T) {
	for name, value := range streamTestValues() {
		t.Run(name, func(t *testing.T) {
			want, err := json.MarshalIndent(value, "", "  ")
			if err != nil {
				t.Fatal(err)
			}
			want = append(want, '\n')
			path := filepath.Join(t.TempDir(), "nested", "out.json")
			if err := writeJSON(path, value); err != nil {
				t.Fatal(err)
			}
			got, err := os.ReadFile(path)
			if err != nil {
				t.Fatal(err)
			}
			if !bytes.Equal(got, want) {
				t.Fatalf("output differs\n got: %s\nwant: %s", got, want)
			}
		})
	}
}

func TestWriteJSONFileModeMatchesWriteFile(t *testing.T) {
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "reference.json"), []byte("[]"), 0o644); err != nil {
		t.Fatal(err)
	}
	reference, err := os.Stat(filepath.Join(dir, "reference.json"))
	if err != nil {
		t.Fatal(err)
	}
	if err := writeJSON(filepath.Join(dir, "out.json"), []int{1}); err != nil {
		t.Fatal(err)
	}
	info, err := os.Stat(filepath.Join(dir, "out.json"))
	if err != nil {
		t.Fatal(err)
	}
	if info.Mode().Perm() != reference.Mode().Perm() {
		t.Fatalf("mode = %v, want %v", info.Mode().Perm(), reference.Mode().Perm())
	}
}

// conflictingTaggedValue builds struct{A int `json:"x"`; B int `json:"x"`; C int}
// reflectively because go vet rejects the literal declaration.
func conflictingTaggedValue() any {
	kind := reflect.StructOf([]reflect.StructField{
		{Name: "A", Type: reflect.TypeOf(0), Tag: `json:"x"`},
		{Name: "B", Type: reflect.TypeOf(0), Tag: `json:"x"`},
		{Name: "C", Type: reflect.TypeOf(0)},
	})
	value := reflect.New(kind).Elem()
	for i := 0; i < 3; i++ {
		value.Field(i).SetInt(int64(i + 1))
	}
	return value.Interface()
}

type conflictingRenamed struct {
	Foo int `json:"Bar"`
	Bar int
}

type omitEverything struct {
	Bool    bool           `json:"bool,omitempty"`
	Int     int            `json:"int,omitempty"`
	Uint    uint           `json:"uint,omitempty"`
	Float   float64        `json:"float,omitempty"`
	Pointer *int           `json:"pointer,omitempty"`
	Any     any            `json:"any,omitempty"`
	Map     map[string]int `json:"map,omitempty"`
	Slice   []int          `json:"slice,omitempty"`
	String  string         `json:"string,omitempty"`
}

type shapeLeaf struct {
	Name string `json:"name"`
	Rest []int  `json:"rest,omitempty"`
}

func TestWriteJSONMatchesMarshalIndentForFieldShapes(t *testing.T) {
	one := 1
	tests := map[string]any{
		"conflicting tagged names":  conflictingTaggedValue(),
		"conflicting renamed field": conflictingRenamed{1, 2},
		"omitempty all empty":       omitEverything{},
		"omitempty empty non-nil":   omitEverything{Map: map[string]int{}, Slice: []int{}, Any: ""},
		"omitempty all set":         omitEverything{Bool: true, Int: 1, Uint: 2, Float: 0.5, Pointer: &one, Any: 3, Map: map[string]int{"a": 1}, Slice: []int{1}, String: "s"},
		"nested arrays":             struct{ Grid [2][2]int }{[2][2]int{{1, 2}, {3, 4}}},
		"slice of nested slices":    [][]int{{1}, {}, nil, {2, 3}},
		"pointers to structs":       []*shapeLeaf{{Name: "a"}, nil, {Name: "b", Rest: []int{1}}},
		"any holding structs":       []any{shapeLeaf{Name: "a"}, &shapeLeaf{Name: "b"}, nil, []shapeLeaf{{Name: "c"}}},
	}
	for name, value := range tests {
		t.Run(name, func(t *testing.T) {
			want, err := json.MarshalIndent(value, "", "  ")
			if err != nil {
				t.Fatal(err)
			}
			want = append(want, '\n')
			path := filepath.Join(t.TempDir(), "out.json")
			if err := writeJSON(path, value); err != nil {
				t.Fatal(err)
			}
			got, err := os.ReadFile(path)
			if err != nil {
				t.Fatal(err)
			}
			if !bytes.Equal(got, want) {
				t.Fatalf("output differs\n got: %s\nwant: %s", got, want)
			}
			compact, err := json.Marshal(value)
			if err != nil {
				t.Fatal(err)
			}
			var buffer bytes.Buffer
			if err := writeCompactJSON(&buffer, value); err != nil || !bytes.Equal(buffer.Bytes(), compact) {
				t.Fatalf("compact differs: %v\n got: %s\nwant: %s", err, buffer.Bytes(), compact)
			}
		})
	}
}

type failingElement struct{ fail bool }

func (e failingElement) MarshalJSON() ([]byte, error) {
	if e.fail {
		return nil, errors.New("marshal failed")
	}
	return []byte(`1`), nil
}

func TestWriteJSONReturnsErrorsAndLeavesNoStagingFiles(t *testing.T) {
	dir := t.TempDir()
	if err := writeJSON(filepath.Join(dir, "out.json"), []failingElement{{}, {fail: true}}); err == nil {
		t.Fatal("expected marshal error")
	}
	if err := os.Mkdir(filepath.Join(dir, "target"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := writeJSON(filepath.Join(dir, "target"), []int{1}); err == nil {
		t.Fatal("expected an error for an unwritable target")
	}
	entries, err := os.ReadDir(dir)
	if err != nil {
		t.Fatal(err)
	}
	for _, entry := range entries {
		if entry.Name() != "out.json" && entry.Name() != "target" {
			t.Fatalf("unexpected file %q", entry.Name())
		}
	}
}

type observedElement struct {
	index int
	last  int
	probe func()
}

func (e observedElement) MarshalJSON() ([]byte, error) {
	if e.index == e.last {
		e.probe()
	}
	return []byte(`{"padding":"xxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxx"}`), nil
}

func TestWriteJSONStreamsLargeSlices(t *testing.T) {
	const elements = 20000
	path := filepath.Join(t.TempDir(), "out.json")
	var sizeBeforeLastElement int64
	probe := func() {
		info, err := os.Stat(path)
		if err != nil {
			t.Error(err)
			return
		}
		sizeBeforeLastElement = info.Size()
	}
	items := make([]observedElement, elements)
	for i := range items {
		items[i] = observedElement{index: i, last: elements - 1, probe: probe}
	}
	if err := writeJSON(path, struct {
		Items []observedElement `json:"items"`
	}{items}); err != nil {
		t.Fatal(err)
	}
	info, err := os.Stat(path)
	if err != nil {
		t.Fatal(err)
	}
	if sizeBeforeLastElement < info.Size()*9/10 {
		t.Fatalf("only %d of %d bytes were on disk before the last element was encoded", sizeBeforeLastElement, info.Size())
	}
}

type benchRecord struct {
	ID         string            `json:"id"`
	Project    string            `json:"project"`
	Name       string            `json:"name"`
	Kind       string            `json:"kind,omitempty"`
	File       string            `json:"file"`
	Line       int               `json:"line"`
	Confidence float64           `json:"confidence"`
	Tags       []string          `json:"tags,omitempty"`
	Evidence   []benchEvidence   `json:"evidence,omitempty"`
	Attributes map[string]string `json:"attributes,omitempty"`
}

type benchEvidence struct {
	File string `json:"file"`
	Line int    `json:"line"`
	Note string `json:"note"`
}

func benchDocument() struct {
	SchemaVersion int           `json:"schema_version"`
	Generated     string        `json:"generated"`
	Records       []benchRecord `json:"records"`
} {
	records := make([]benchRecord, 20000)
	for i := range records {
		records[i] = benchRecord{
			ID: fmt.Sprintf("symbol:%d", i), Project: "services/orders", Name: fmt.Sprintf("Handler%d <T>", i), Kind: "method",
			File: fmt.Sprintf("src/main/java/com/example/orders/Handler%d.java", i), Line: i % 900, Confidence: 0.75,
			Tags:       []string{"public", "spring", "endpoint"},
			Evidence:   []benchEvidence{{File: "src/A.java", Line: 3, Note: "declared here"}, {File: "src/B.java", Line: 9, Note: "called from & here"}},
			Attributes: map[string]string{"visibility": "public", "owner": "orders"},
		}
	}
	return struct {
		SchemaVersion int           `json:"schema_version"`
		Generated     string        `json:"generated"`
		Records       []benchRecord `json:"records"`
	}{3, "2026-01-01T00:00:00Z", records}
}

func BenchmarkWriteJSON(b *testing.B) {
	document := benchDocument()
	dir := b.TempDir()
	b.Run("streaming", func(b *testing.B) {
		b.ReportAllocs()
		for i := 0; i < b.N; i++ {
			if err := writeJSON(filepath.Join(dir, "stream.json"), document); err != nil {
				b.Fatal(err)
			}
		}
	})
	b.Run("MarshalIndent+WriteFile", func(b *testing.B) {
		b.ReportAllocs()
		for i := 0; i < b.N; i++ {
			body, err := json.MarshalIndent(document, "", "  ")
			if err != nil {
				b.Fatal(err)
			}
			if err := os.WriteFile(filepath.Join(dir, "baseline.json"), append(body, '\n'), 0o644); err != nil {
				b.Fatal(err)
			}
		}
	})
}
