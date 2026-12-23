// Package scip reads symbol reference evidence from binary SCIP indexes.
package scip

import (
	"fmt"
	"io"
	"io/fs"
	"math"
	"sort"
	"strings"
	"unicode"
	"unicode/utf8"

	"google.golang.org/protobuf/encoding/protowire"
)

const (
	maxIndexBytes  = 128 * 1024 * 1024
	maxDocuments   = 100_000
	maxOccurrences = 1_000_000
	maxSymbolBytes = 16 * 1024
	maxPathBytes   = 4096

	definitionRole        = 1
	forwardDefinitionRole = 64
)

// Reference links a SCIP occurrence to its unique definition within the index.
// Both paths are project-relative and both line numbers are one-based.
type Reference struct {
	DefinitionPath string
	DefinitionLine int
	ReferencePath  string
	ReferenceLine  int
	Symbol         string
}

type symbolKey struct {
	symbol string
	scope  string
}

type sourceRange struct {
	startLine, startColumn, endLine, endColumn int
}

type definition struct {
	path      string
	position  sourceRange
	ambiguous bool
}

type usage struct {
	key  symbolKey
	path string
	line int
}

type occurrence struct {
	symbol   string
	roles    uint64
	position sourceRange
}

type indexReader struct {
	documents   map[string]struct{}
	definitions map[symbolKey]definition
	usages      []usage
	occurrences int
}

// Read reads a standard binary SCIP Index. Unresolved symbols and symbols with
// conflicting definition locations are omitted. The reader never opens paths
// or uses embedded source text, and it cannot verify the index's freshness.
func Read(r io.Reader) ([]Reference, error) {
	data, err := io.ReadAll(io.LimitReader(r, maxIndexBytes+1))
	if err != nil {
		return nil, fmt.Errorf("read SCIP index: %w", err)
	}
	if len(data) > maxIndexBytes {
		return nil, fmt.Errorf("SCIP index exceeds %d bytes", maxIndexBytes)
	}
	reader := indexReader{
		documents:   make(map[string]struct{}),
		definitions: make(map[symbolKey]definition),
	}
	if err := reader.readIndex(data); err != nil {
		return nil, err
	}
	return reader.references(), nil
}

func (r *indexReader) readIndex(data []byte) error {
	metadataSeen := false
	for len(data) != 0 {
		field, rest, err := consumeField(data)
		if err != nil {
			return err
		}
		data = rest
		if !metadataSeen && field.number != 1 {
			return fmt.Errorf("SCIP index must start with metadata")
		}
		switch field.number {
		case 1: // Index.metadata
			if metadataSeen || field.typ != protowire.BytesType {
				return fmt.Errorf("invalid SCIP metadata")
			}
			metadataSeen = true
		case 2: // Index.documents
			if field.typ != protowire.BytesType {
				return fmt.Errorf("invalid SCIP document field")
			}
			number := len(r.documents) + 1
			if err := r.readDocument(field.bytes); err != nil {
				return fmt.Errorf("SCIP document %d: %w", number, err)
			}
		}
	}
	if !metadataSeen {
		return fmt.Errorf("SCIP index is missing metadata")
	}
	return nil
}

func (r *indexReader) readDocument(data []byte) error {
	if len(r.documents) >= maxDocuments {
		return fmt.Errorf("SCIP index exceeds %d documents", maxDocuments)
	}
	path, err := documentPath(data)
	if err != nil {
		return err
	}
	if _, exists := r.documents[path]; exists {
		return fmt.Errorf("duplicate document path")
	}
	r.documents[path] = struct{}{}
	// A document can place its relative path after its occurrences. Read the
	// path first so local symbols can be scoped without buffering occurrences.
	for len(data) != 0 {
		field, rest, err := consumeField(data)
		if err != nil {
			return err
		}
		data = rest
		if field.number != 2 { // Document.occurrences
			continue
		}
		if field.typ != protowire.BytesType {
			return fmt.Errorf("invalid occurrence field")
		}
		r.occurrences++
		if r.occurrences > maxOccurrences {
			return fmt.Errorf("SCIP index exceeds %d occurrences", maxOccurrences)
		}
		occ, err := readOccurrence(field.bytes)
		if err != nil {
			return fmt.Errorf("occurrence %d: %w", r.occurrences, err)
		}
		if occ.symbol != "" {
			r.addOccurrence(path, occ)
		}
	}
	return nil
}

func documentPath(data []byte) (string, error) {
	var path string
	for len(data) != 0 {
		field, rest, err := consumeField(data)
		if err != nil {
			return "", err
		}
		data = rest
		if field.number != 1 { // Document.relative_path
			continue
		}
		if path != "" || field.typ != protowire.BytesType || len(field.bytes) > maxPathBytes || !validPath(string(field.bytes)) {
			return "", fmt.Errorf("invalid or duplicate document path")
		}
		path = string(field.bytes)
	}
	if path == "" {
		return "", fmt.Errorf("missing document path")
	}
	return path, nil
}

func validPath(path string) bool {
	return len(path) <= maxPathBytes && path != "." && fs.ValidPath(path) &&
		!strings.ContainsAny(path, "\\:") && strings.IndexFunc(path, unicode.IsControl) == -1
}

func (r *indexReader) addOccurrence(path string, occ occurrence) {
	key := symbolKey{symbol: occ.symbol}
	if strings.HasPrefix(occ.symbol, "local ") {
		key.scope = path
	}
	if occ.roles&definitionRole != 0 && occ.roles&forwardDefinitionRole == 0 {
		current, exists := r.definitions[key]
		if !exists {
			r.definitions[key] = definition{path: path, position: occ.position}
		} else if current.path != path || current.position != occ.position {
			current.ambiguous = true
			r.definitions[key] = current
		}
		return
	}
	r.usages = append(r.usages, usage{key: key, path: path, line: occ.position.startLine + 1})
}

func (r *indexReader) references() []Reference {
	result := make([]Reference, 0)
	for _, use := range r.usages {
		def, ok := r.definitions[use.key]
		if !ok || def.ambiguous {
			continue
		}
		result = append(result, Reference{
			DefinitionPath: def.path,
			DefinitionLine: def.position.startLine + 1,
			ReferencePath:  use.path,
			ReferenceLine:  use.line,
			Symbol:         use.key.symbol,
		})
	}
	sort.Slice(result, func(i, j int) bool {
		a, b := result[i], result[j]
		switch {
		case a.DefinitionPath != b.DefinitionPath:
			return a.DefinitionPath < b.DefinitionPath
		case a.DefinitionLine != b.DefinitionLine:
			return a.DefinitionLine < b.DefinitionLine
		case a.ReferencePath != b.ReferencePath:
			return a.ReferencePath < b.ReferencePath
		case a.ReferenceLine != b.ReferenceLine:
			return a.ReferenceLine < b.ReferenceLine
		default:
			return a.Symbol < b.Symbol
		}
	})
	unique := result[:0]
	for _, ref := range result {
		if len(unique) == 0 || unique[len(unique)-1] != ref {
			unique = append(unique, ref)
		}
	}
	return unique
}

func readOccurrence(data []byte) (occurrence, error) {
	var occ occurrence
	var legacy [4]int
	legacyCount := 0
	var typed bool
	for len(data) != 0 {
		field, rest, err := consumeField(data)
		if err != nil {
			return occurrence{}, err
		}
		data = rest
		switch field.number {
		case 1: // Occurrence.range (deprecated, packed or unpacked)
			if err := appendLegacyRange(field, &legacy, &legacyCount); err != nil {
				return occurrence{}, err
			}
		case 2: // Occurrence.symbol
			if field.typ != protowire.BytesType || len(field.bytes) > maxSymbolBytes || !utf8.Valid(field.bytes) {
				return occurrence{}, fmt.Errorf("invalid symbol field")
			}
			occ.symbol = string(field.bytes)
			if strings.HasPrefix(occ.symbol, "local") && !validLocalSymbol(occ.symbol) {
				return occurrence{}, fmt.Errorf("invalid local symbol")
			}
		case 3: // Occurrence.symbol_roles
			if field.typ != protowire.VarintType || field.value > math.MaxInt32 {
				return occurrence{}, fmt.Errorf("invalid symbol roles")
			}
			occ.roles = field.value
		case 8, 9: // Occurrence.single_line_range / multi_line_range
			if field.typ != protowire.BytesType {
				return occurrence{}, fmt.Errorf("invalid typed range")
			}
			occ.position, err = readTypedRange(field.bytes, field.number == 9)
			if err != nil {
				return occurrence{}, err
			}
			typed = true
		}
	}
	if !typed {
		switch legacyCount {
		case 3:
			occ.position = sourceRange{legacy[0], legacy[1], legacy[0], legacy[2]}
		case 4:
			occ.position = sourceRange{legacy[0], legacy[1], legacy[2], legacy[3]}
		default:
			return occurrence{}, fmt.Errorf("SCIP occurrence requires a three- or four-element range")
		}
	}
	if !occ.position.valid() {
		return occurrence{}, fmt.Errorf("invalid occurrence range")
	}
	return occ, nil
}

func validLocalSymbol(symbol string) bool {
	id, found := strings.CutPrefix(symbol, "local ")
	return found && len(id) != 0 && strings.IndexFunc(id, func(c rune) bool {
		return !(c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z' ||
			c >= '0' && c <= '9' || strings.ContainsRune("_+-$", c))
	}) == -1
}

func appendLegacyRange(field wireField, coordinates *[4]int, count *int) error {
	add := func(value uint64) error {
		if *count == len(coordinates) || value > math.MaxInt32 {
			return fmt.Errorf("invalid SCIP legacy range coordinate")
		}
		coordinates[*count] = int(value)
		*count = *count + 1
		return nil
	}
	switch field.typ {
	case protowire.VarintType:
		return add(field.value)
	case protowire.BytesType:
		data := field.bytes
		for len(data) != 0 {
			value, n := protowire.ConsumeVarint(data)
			if n < 0 {
				return protowire.ParseError(n)
			}
			if err := add(value); err != nil {
				return err
			}
			data = data[n:]
		}
		return nil
	default:
		return fmt.Errorf("invalid SCIP legacy range field")
	}
}

func readTypedRange(data []byte, multiLine bool) (sourceRange, error) {
	var values [4]int
	maxField := protowire.Number(3)
	if multiLine {
		maxField = 4
	}
	for len(data) != 0 {
		field, rest, err := consumeField(data)
		if err != nil {
			return sourceRange{}, err
		}
		data = rest
		if field.number > maxField {
			continue
		}
		if field.typ != protowire.VarintType || field.value > math.MaxInt32 {
			return sourceRange{}, fmt.Errorf("invalid SCIP typed range coordinate")
		}
		values[field.number-1] = int(field.value)
	}
	if multiLine {
		return sourceRange{values[0], values[1], values[2], values[3]}, nil
	}
	return sourceRange{values[0], values[1], values[0], values[2]}, nil
}

func (r sourceRange) valid() bool {
	return r.startLine < math.MaxInt32 &&
		(r.endLine > r.startLine || (r.endLine == r.startLine && r.endColumn >= r.startColumn))
}

type wireField struct {
	number protowire.Number
	typ    protowire.Type
	bytes  []byte
	value  uint64
}

func consumeField(data []byte) (wireField, []byte, error) {
	number, typ, n := protowire.ConsumeTag(data)
	if n < 0 {
		return wireField{}, nil, protowire.ParseError(n)
	}
	if !number.IsValid() {
		return wireField{}, nil, fmt.Errorf("invalid protobuf field number")
	}
	field := wireField{number: number, typ: typ}
	data = data[n:]
	switch typ {
	case protowire.BytesType:
		field.bytes, n = protowire.ConsumeBytes(data)
	case protowire.VarintType:
		field.value, n = protowire.ConsumeVarint(data)
	case protowire.Fixed32Type, protowire.Fixed64Type:
		n = protowire.ConsumeFieldValue(number, typ, data)
	default:
		// SCIP uses proto3, whose schema does not contain groups.
		return wireField{}, nil, fmt.Errorf("unsupported protobuf wire type")
	}
	if n < 0 {
		return wireField{}, nil, protowire.ParseError(n)
	}
	return field, data[n:], nil
}
