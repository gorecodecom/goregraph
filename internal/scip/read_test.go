package scip

import (
	"bytes"
	"errors"
	"io"
	"math"
	"reflect"
	"strings"
	"testing"

	"google.golang.org/protobuf/encoding/protowire"
)

const (
	symbolSave       = "scip-java maven example . Service#save()."
	symbolSaveOther  = "scip-java maven example . OtherService#save()."
	symbolDuplicate  = "scip-java maven example . Duplicate#save()."
	symbolUnresolved = "scip-java maven example . Unresolved#save()."
)

func TestReadResolvesUniqueSymbolsAndScopesLocals(t *testing.T) {
	// References precede definitions, and one document places its path after
	// its occurrences. Definitions are matched by the full symbol identity.
	index := scipIndex(
		scipDocument("src/Caller.java",
			scipOccurrence(symbolSave, 0, packedRange(8, 2, 6)),
			scipOccurrence(symbolSave, 0, typedRange(8, 20, 24)),
			scipOccurrence(symbolSaveOther, 2, unpackedRange(10, 4, 8)),
			scipOccurrence(symbolDuplicate, 0, packedRange(12, 0, 4)),
			scipOccurrence(symbolUnresolved, 0, packedRange(13, 0, 4)),
			scipOccurrence("local 1", 1, typedRange(1, 0, 3)),
			scipOccurrence("local 1", 0, typedRange(2, 0, 3)),
			scipOccurrence("local 2", 0, typedRange(3, 0, 3)),
		),
		scipDocument("src/Service.java",
			scipOccurrence(symbolSave, 1, typedRange(4, 0, 4)),
			scipOccurrence(symbolSave, 1, packedRange(4, 0, 4)),
			scipOccurrence(symbolDuplicate, 1, packedRange(5, 0, 4)),
			scipOccurrence("local 1", 1, packedRange(2, 0, 3)),
			scipOccurrence("local 2", 1, packedRange(3, 0, 3)),
			scipOccurrence("local 1", 0, packedRange(4, 0, 3)),
		),
		scipDocument("src/OtherService.java",
			scipOccurrence(symbolSaveOther, 1, typedRange(1, 0, 4)),
			scipOccurrence(symbolDuplicate, 1, packedRange(1, 0, 4)),
		),
	)
	got, err := Read(bytes.NewReader(index))
	if err != nil {
		t.Fatal(err)
	}
	want := []Reference{
		{"src/Caller.java", 2, "src/Caller.java", 3, "local 1"},
		{"src/OtherService.java", 2, "src/Caller.java", 11, symbolSaveOther},
		{"src/Service.java", 3, "src/Service.java", 5, "local 1"},
		{"src/Service.java", 5, "src/Caller.java", 9, symbolSave},
	}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("references = %+v, want %+v", got, want)
	}
}

func TestReadForwardDeclarationsAndTypedMultilineRanges(t *testing.T) {
	index := scipIndex(
		scipDocument("a.go",
			scipOccurrence(symbolSave, 1, packedRange(2, 1, 4, 0)),
			scipOccurrence(symbolSaveOther, 1, packedRange(4, 0, 1)),
			scipOccurrence(symbolSaveOther, 1, packedRange(4, 2, 3)),
		),
		scipDocument("b.go",
			scipOccurrence(symbolSave, forwardDefinitionRole|definitionRole, typedRange(7, 0, 0)),
			scipOccurrence(symbolSave, 0, append(packedRange(99, 0, 0), typedRange(8, 1, 10, 0)...)),
			scipOccurrence(symbolSaveOther, 0, packedRange(5, 0, 1)),
			scipOccurrence(symbolUnresolved, forwardDefinitionRole|definitionRole, typedRange(2, 0, 3)),
			scipOccurrence(symbolUnresolved, 0, packedRange(3, 0, 1)),
		),
	)
	got, err := Read(bytes.NewReader(index))
	if err != nil {
		t.Fatal(err)
	}
	want := []Reference{
		{"a.go", 3, "b.go", 8, symbolSave},
		{"a.go", 3, "b.go", 9, symbolSave},
	}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("references = %+v, want %+v", got, want)
	}
}

func TestReadIgnoresUnrelatedPayloads(t *testing.T) {
	doc := scipDocument("file.go", scipOccurrence("", 0, packedRange(0, 0, 1)))
	doc = bytesField(doc, 3, []byte("ignored symbol metadata"))
	doc = bytesField(doc, 5, []byte("ignored embedded source"))
	index := bytesField(scipIndex(doc), 3, []byte("ignored external symbol"))
	index = varintField(index, 20, 42)
	got, err := Read(bytes.NewReader(index))
	if err != nil || len(got) != 0 {
		t.Fatalf("Read = %+v, %v", got, err)
	}
}

func TestReadRejectsUnsafeDocumentPaths(t *testing.T) {
	for _, path := range []string{
		"", ".", "/abs.go", "../escape.go", "src/../file.go", "src/./file.go",
		"src//file.go", "C:/file.go", "C:relative.go", "src\\file.go", "file.go\x00",
		"file.go\n", string([]byte{0xff}), strings.Repeat("a", maxPathBytes+1),
	} {
		t.Run(path, func(t *testing.T) {
			refs, err := Read(bytes.NewReader(scipIndex(scipDocument(path))))
			if refs != nil || err == nil {
				t.Fatalf("Read accepted unsafe path %q", path)
			}
		})
	}
}

func TestReadRejectsMalformedIndexes(t *testing.T) {
	validDoc := scipDocument("file.go", scipOccurrence(symbolSave, 1, packedRange(1, 2, 3)))
	for _, tc := range []struct {
		name string
		data []byte
	}{
		{"empty", nil},
		{"no metadata", bytesField(nil, 2, validDoc)},
		{"duplicate metadata", bytesField(scipIndex(), 1, nil)},
		{"duplicate document", scipIndex(validDoc, validDoc)},
		{"duplicate path", scipIndex(bytesField(validDoc, 1, []byte("another.go")))},
		{"truncated document", append(scipIndex(), 0x12, 0x08, 0x00)},
		{"invalid tag", append(scipIndex(), 0x00)},
		{"invalid wire type", append(scipIndex(), 0x1b)},
		{"invalid occurrence field", scipIndex(varintField(validDoc, 2, 1))},
		{"missing range", scipIndex(scipDocument("bad.go", scipOccurrence(symbolSave, 1, nil)))},
		{"short range", scipIndex(scipDocument("bad.go", scipOccurrence(symbolSave, 1, packedRange(1, 2))))},
		{"long range", scipIndex(scipDocument("bad.go", scipOccurrence(symbolSave, 1, packedRange(1, 2, 3, 4, 5))))},
		{"negative range coordinate", scipIndex(scipDocument("bad.go", scipOccurrence(symbolSave, 1, packedRange(math.MaxUint64, 0, 1))))},
		{"backward range", scipIndex(scipDocument("bad.go", scipOccurrence(symbolSave, 1, packedRange(1, 2, 1))))},
		{"backward multiline", scipIndex(scipDocument("bad.go", scipOccurrence(symbolSave, 1, typedRange(2, 1, 1, 1))))},
		{"line beyond one-based limit", scipIndex(scipDocument("bad.go", scipOccurrence(symbolSave, 1, packedRange(math.MaxInt32, 0, 0))))},
		{"wrong role type", scipIndex(scipDocument("bad.go", bytesField(scipOccurrence(symbolSave, 1, packedRange(0, 0, 0)), 3, nil)))},
		{"missing local ID", scipIndex(scipDocument("bad.go", scipOccurrence("local ", 1, packedRange(0, 0, 0))))},
		{"invalid local ID", scipIndex(scipDocument("bad.go", scipOccurrence("local 1 2", 1, packedRange(0, 0, 0))))},
		{"oversized symbol", scipIndex(scipDocument("bad.go", scipOccurrence(strings.Repeat("a", maxSymbolBytes+1), 1, packedRange(0, 0, 0))))},
	} {
		t.Run(tc.name, func(t *testing.T) {
			got, err := Read(bytes.NewReader(tc.data))
			if err == nil || got != nil {
				t.Fatalf("malformed SCIP index accepted: %+v, %v", got, err)
			}
		})
	}
}

func TestReadOccurrenceLimit(t *testing.T) {
	reader := indexReader{
		documents:   make(map[string]struct{}),
		definitions: make(map[symbolKey]definition),
		occurrences: maxOccurrences,
	}
	err := reader.readDocument(scipDocument("src/main.go", scipOccurrence(symbolSave, 1, packedRange(0, 0, 0))))
	if err == nil || !strings.Contains(err.Error(), "occurrences") || len(reader.definitions) != 0 {
		t.Fatalf("occurrence limit was not enforced: %v", err)
	}
}

func TestReadPropagatesReaderError(t *testing.T) {
	want := errors.New("incomplete stream")
	got, err := Read(io.MultiReader(bytes.NewReader(scipIndex()), failingReader{want}))
	if got != nil || !errors.Is(err, want) {
		t.Fatalf("Read = %+v, %v", got, err)
	}
}

type failingReader struct{ err error }

func (r failingReader) Read([]byte) (int, error) { return 0, r.err }

func scipIndex(documents ...[]byte) []byte {
	out := bytesField(nil, 1, nil)
	for _, doc := range documents {
		out = bytesField(out, 2, doc)
	}
	return out
}

func scipDocument(path string, occurrences ...[]byte) []byte {
	var out []byte
	for _, occ := range occurrences {
		out = bytesField(out, 2, occ)
	}
	return bytesField(out, 1, []byte(path))
}

func scipOccurrence(symbol string, roles uint64, position []byte) []byte {
	out := bytesField(append([]byte(nil), position...), 2, []byte(symbol))
	return varintField(out, 3, roles)
}

func packedRange(values ...uint64) []byte {
	var packed []byte
	for _, value := range values {
		packed = protowire.AppendVarint(packed, value)
	}
	return bytesField(nil, 1, packed)
}

func unpackedRange(values ...uint64) []byte {
	var out []byte
	for _, value := range values {
		out = varintField(out, 1, value)
	}
	return out
}

func typedRange(values ...uint64) []byte {
	var out []byte
	for i, value := range values {
		if value != 0 {
			out = varintField(out, protowire.Number(i+1), value)
		}
	}
	field := protowire.Number(8)
	if len(values) == 4 {
		field = 9
	}
	return bytesField(nil, field, out)
}

func bytesField(dst []byte, number protowire.Number, payload []byte) []byte {
	return protowire.AppendBytes(protowire.AppendTag(dst, number, protowire.BytesType), payload)
}

func varintField(dst []byte, number protowire.Number, value uint64) []byte {
	return protowire.AppendVarint(protowire.AppendTag(dst, number, protowire.VarintType), value)
}
