package scan

import (
	"bufio"
	"bytes"
	"encoding"
	"encoding/json"
	"io"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"sync"
)

const jsonIndent = "  "

var (
	jsonMarshalerType     = reflect.TypeOf((*json.Marshaler)(nil)).Elem()
	jsonTextMarshalerType = reflect.TypeOf((*encoding.TextMarshaler)(nil)).Elem()
	jsonStructPlans       sync.Map
)

// writeJSON writes value as indented JSON with a trailing newline. The bytes
// equal json.MarshalIndent(value, "", "  ") plus "\n", but the top-level
// structure is written piece by piece so the whole document is never held in
// memory. Like os.WriteFile it writes the target in place, so a failed write
// can leave a partial file; callers write into staging directories.
func writeJSON(path string, value any) (err error) {
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return err
	}
	file, err := os.OpenFile(path, os.O_WRONLY|os.O_CREATE|os.O_TRUNC, 0o644)
	if err != nil {
		return err
	}
	defer func() {
		if closeErr := file.Close(); err == nil {
			err = closeErr
		}
	}()
	buffered := bufio.NewWriterSize(file, 64<<10)
	if err = newJSONStream(buffered, true).encode(reflect.ValueOf(value), 0); err != nil {
		return err
	}
	if err = buffered.WriteByte('\n'); err != nil {
		return err
	}
	return buffered.Flush()
}

// writeCompactJSON writes value like json.Marshal does, without holding the
// whole document in memory.
func writeCompactJSON(w io.Writer, value any) error {
	buffered := bufio.NewWriterSize(w, 64<<10)
	if err := newJSONStream(buffered, false).encode(reflect.ValueOf(value), 0); err != nil {
		return err
	}
	return buffered.Flush()
}

type jsonField struct {
	index     int
	name      string
	omitEmpty bool
}

// jsonStream writes a value in the byte format of json.Marshal, or of
// json.MarshalIndent with a two-space indent. Structs near the top and the
// slices below them are expanded; each slice element and everything deeper is
// handed to encoding/json as a whole, which keeps its escaping and formatting
// rules authoritative and bounds extra memory by the largest element.
type jsonStream struct {
	w        *bufio.Writer
	indented bool
	encoder  *json.Encoder
	scratch  *bytes.Buffer
	prefixes []string
}

// jsonStructExpandDepth is the nesting depth down to which structs are
// written field by field.
const jsonStructExpandDepth = 2

func newJSONStream(w *bufio.Writer, indented bool) jsonStream {
	scratch := &bytes.Buffer{}
	return jsonStream{w: w, indented: indented, encoder: json.NewEncoder(scratch), scratch: scratch}
}

func (s jsonStream) lineBreak(depth int) error {
	if !s.indented {
		return nil
	}
	if err := s.w.WriteByte('\n'); err != nil {
		return err
	}
	_, err := s.w.WriteString(s.indentation(depth))
	return err
}

func (s jsonStream) indentation(depth int) string {
	return strings.Repeat(jsonIndent, depth)
}

// encode writes v at the given nesting depth, without the indentation of its
// first line.
func (s jsonStream) encode(v reflect.Value, depth int) error {
	if !v.IsValid() {
		_, err := s.w.WriteString("null")
		return err
	}
	switch v.Kind() {
	case reflect.Pointer, reflect.Interface:
		if v.IsNil() {
			_, err := s.w.WriteString("null")
			return err
		}
		if !hasJSONMarshaler(v) {
			return s.encode(v.Elem(), depth)
		}
	case reflect.Slice, reflect.Array:
		if !hasJSONMarshaler(v) && expandableElement(v.Type().Elem()) {
			return s.encodeList(v, depth)
		}
	case reflect.Struct:
		if depth < jsonStructExpandDepth && !hasJSONMarshaler(v) {
			if fields, ok := jsonStructFields(v.Type()); ok {
				return s.encodeObject(v, fields, depth)
			}
		}
	}
	return s.encodeLeaf(v, depth)
}

func (s jsonStream) encodeList(v reflect.Value, depth int) error {
	if v.Kind() == reflect.Slice && v.IsNil() {
		_, err := s.w.WriteString("null")
		return err
	}
	if v.Len() == 0 {
		_, err := s.w.WriteString("[]")
		return err
	}
	if err := s.w.WriteByte('['); err != nil {
		return err
	}
	for i := 0; i < v.Len(); i++ {
		if i > 0 {
			if err := s.w.WriteByte(','); err != nil {
				return err
			}
		}
		if err := s.lineBreak(depth + 1); err != nil {
			return err
		}
		if err := s.encodeLeaf(v.Index(i), depth+1); err != nil {
			return err
		}
	}
	if err := s.lineBreak(depth); err != nil {
		return err
	}
	return s.w.WriteByte(']')
}

func (s jsonStream) encodeObject(v reflect.Value, fields []jsonField, depth int) error {
	written := 0
	for _, field := range fields {
		value := v.Field(field.index)
		if field.omitEmpty && isEmptyJSONValue(value) {
			continue
		}
		opening := byte(',')
		if written == 0 {
			opening = '{'
		}
		if err := s.w.WriteByte(opening); err != nil {
			return err
		}
		if err := s.lineBreak(depth + 1); err != nil {
			return err
		}
		key := `"` + field.name + `":`
		if s.indented {
			key += " "
		}
		if _, err := s.w.WriteString(key); err != nil {
			return err
		}
		if err := s.encode(value, depth+1); err != nil {
			return err
		}
		written++
	}
	if written == 0 {
		_, err := s.w.WriteString("{}")
		return err
	}
	if err := s.lineBreak(depth); err != nil {
		return err
	}
	return s.w.WriteByte('}')
}

func (s jsonStream) encodeLeaf(v reflect.Value, depth int) error {
	target := v
	if v.CanAddr() {
		target = v.Addr()
	}
	s.scratch.Reset()
	if s.indented {
		s.encoder.SetIndent(s.indentation(depth), jsonIndent)
	}
	if err := s.encoder.Encode(target.Interface()); err != nil {
		return err
	}
	// Encode terminates the value with a line feed.
	_, err := s.w.Write(bytes.TrimSuffix(s.scratch.Bytes(), []byte("\n")))
	return err
}

// expandableElement reports whether a slice of this element type is worth
// writing element by element; slices of scalars and bytes are cheaper whole.
func expandableElement(t reflect.Type) bool {
	switch t.Kind() {
	case reflect.Struct, reflect.Pointer, reflect.Interface, reflect.Map, reflect.Slice, reflect.Array:
		return true
	}
	return false
}

func hasJSONMarshaler(v reflect.Value) bool {
	t := v.Type()
	if t.Implements(jsonMarshalerType) || t.Implements(jsonTextMarshalerType) {
		return true
	}
	if v.CanAddr() {
		pointer := reflect.PointerTo(t)
		return pointer.Implements(jsonMarshalerType) || pointer.Implements(jsonTextMarshalerType)
	}
	return false
}

type jsonStructPlan struct {
	fields []jsonField
	ok     bool
}

// jsonStructFields returns the encoded fields of a struct type in declaration
// order. It reports false for shapes whose encoding/json rules are not
// replicated here: embedded fields, tag options other than omitempty and
// unusual field names.
func jsonStructFields(t reflect.Type) ([]jsonField, bool) {
	if cached, ok := jsonStructPlans.Load(t); ok {
		plan := cached.(jsonStructPlan)
		return plan.fields, plan.ok
	}
	fields, ok := buildJSONStructFields(t)
	jsonStructPlans.Store(t, jsonStructPlan{fields: fields, ok: ok})
	return fields, ok
}

func buildJSONStructFields(t reflect.Type) ([]jsonField, bool) {
	var fields []jsonField
	names := map[string]bool{}
	for i := 0; i < t.NumField(); i++ {
		field := t.Field(i)
		if field.Anonymous {
			return nil, false
		}
		if !field.IsExported() {
			continue
		}
		tag := field.Tag.Get("json")
		if tag == "-" {
			continue
		}
		name, options, _ := strings.Cut(tag, ",")
		omitEmpty := false
		if options != "" {
			if options != "omitempty" {
				return nil, false
			}
			omitEmpty = true
		}
		if name == "" {
			name = field.Name
		}
		for _, r := range name {
			if r > 127 || (r != '_' && r != '-' && r != '.' && (r < '0' || r > '9') && (r < 'a' || r > 'z') && (r < 'A' || r > 'Z')) {
				return nil, false
			}
		}
		if names[name] {
			return nil, false
		}
		names[name] = true
		fields = append(fields, jsonField{index: i, name: name, omitEmpty: omitEmpty})
	}
	return fields, true
}

func isEmptyJSONValue(v reflect.Value) bool {
	switch v.Kind() {
	case reflect.Array, reflect.Map, reflect.Slice, reflect.String:
		return v.Len() == 0
	case reflect.Bool:
		return !v.Bool()
	case reflect.Int, reflect.Int8, reflect.Int16, reflect.Int32, reflect.Int64:
		return v.Int() == 0
	case reflect.Uint, reflect.Uint8, reflect.Uint16, reflect.Uint32, reflect.Uint64, reflect.Uintptr:
		return v.Uint() == 0
	case reflect.Float32, reflect.Float64:
		return v.Float() == 0
	case reflect.Interface, reflect.Pointer:
		return v.IsNil()
	}
	return false
}
