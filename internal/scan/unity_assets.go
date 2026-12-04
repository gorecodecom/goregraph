package scan

import (
	"context"
	"fmt"
	"io"
	"path"
	"regexp"
	"sort"
	"strings"

	"go.yaml.in/yaml/v3"
)

const (
	unityHeaderPrefix   = "--- !u!"
	unityTagPrefix      = "%TAG"
	unityTagReplacement = "# Unity tag directive"
)

// unityDocumentHeader matches one complete line without its line feed.
var unityDocumentHeader = regexp.MustCompile(`^--- !u!([0-9]+) &(-?[0-9]+)(?: stripped)?[ \t]*\r?$`)
var unityGUID = regexp.MustCompile(`^[a-fA-F0-9]{32}$`)

// unityFile is the compact result of decoding one Unity source. It keeps only
// what asset resolution needs, so no file body or YAML tree outlives its parse.
type unityFile struct {
	path         string
	guid         string
	invalidMeta  bool
	invalidAsset bool
	objects      []unityObject
}

type unityObject struct {
	node       AssetNodeRecord
	references []AssetReferenceRecord
	serialized unitySerialized
}

type unitySerialized struct {
	keys      []unityKey
	callbacks []unityCallback
}

type unityKey struct {
	name string
	line int
}

type unityCallback struct {
	prefix string
	method string
	mode   string
	line   int
}

// parseUnityFile decodes one Unity source document by document so at most one
// YAML tree is alive at a time.
func parseUnityFile(ctx context.Context, file FileRecord, body string) (unityFile, error) {
	parsed := unityFile{path: file.Path}
	if err := ctx.Err(); err != nil {
		return parsed, err
	}
	if path.Ext(file.Path) == ".meta" {
		var meta struct {
			GUID string `yaml:"guid"`
		}
		if err := yaml.Unmarshal([]byte(body), &meta); err != nil {
			parsed.invalidMeta = true
		} else if unityGUID.MatchString(meta.GUID) {
			parsed.guid = strings.ToLower(meta.GUID)
		}
	}
	headers := unityDocumentHeaders(body)
	if len(headers) == 0 {
		return parsed, nil
	}
	decoder := yaml.NewDecoder(&unityNormalizer{body: body, headers: headers})
	for document := 0; ; document++ {
		if err := ctx.Err(); err != nil {
			return parsed, err
		}
		var node yaml.Node
		err := decoder.Decode(&node)
		if err == io.EOF {
			break
		}
		if err != nil {
			parsed.invalidAsset = true
			break
		}
		if document >= len(headers) || len(node.Content) == 0 {
			continue
		}
		header := headers[document]
		// A substring would keep the whole file body reachable through the record.
		localID := strings.Clone(body[header.idStart:header.idEnd])
		root := node.Content[0]
		if root.Kind != yaml.MappingNode || len(root.Content) < 2 {
			continue
		}
		kind := root.Content[0].Value
		values := root.Content[1]
		name := unityScalar(values, "m_Name")
		if name == "" {
			name = kind + " " + localID
		}
		object := AssetNodeRecord{ID: stableID("unity-object", file.Path, localID), File: file.Path, Line: root.Line, Language: "unity", Kind: kind, Name: name, LocalID: localID, Properties: map[string]any{}}
		for _, key := range []string{"m_IsActive", "m_Enabled", "m_Layer", "m_TagString", "m_LoopTime", "m_Speed", "m_IsTrigger", "m_Weight", "m_ApplyRootMotion"} {
			if value := unityScalar(values, key); value != "" {
				object.Properties[key] = value
			}
		}
		compact := unityObject{node: object}
		unityReferences(values, "", object, &compact.references)
		for i := 0; i+1 < len(values.Content); i += 2 {
			compact.serialized.keys = append(compact.serialized.keys, unityKey{name: values.Content[i].Value, line: values.Content[i].Line})
		}
		unityCallbacks(values, "", &compact.serialized.callbacks)
		parsed.objects = append(parsed.objects, compact)
	}
	return parsed, nil
}

// unityHeader locates one Unity document header line and its local object ID
// as byte offsets into the file body.
type unityHeader struct {
	line    int
	idStart int
	idEnd   int
}

// unityDocumentHeaders lists the Unity document headers in file order without
// copying the body. Only lines starting at column zero can be headers.
func unityDocumentHeaders(body string) []unityHeader {
	var headers []unityHeader
	for pos := 0; pos < len(body); {
		end := unityLineEnd(body, pos)
		if line := body[pos:end]; strings.HasPrefix(line, unityHeaderPrefix) {
			if match := unityDocumentHeader.FindStringSubmatchIndex(line); match != nil {
				headers = append(headers, unityHeader{line: pos, idStart: pos + match[4], idEnd: pos + match[5]})
			}
		}
		pos = end + 1
	}
	return headers
}

// unityLineEnd returns the offset of the line feed ending the line at pos, or
// len(body) for an unterminated last line.
func unityLineEnd(body string, pos int) int {
	if i := strings.IndexByte(body[pos:], '\n'); i >= 0 {
		return pos + i
	}
	return len(body)
}

// unityNormalizer streams a Unity file as plain YAML. Document header lines
// become "---" and %TAG directive lines become comments, which the YAML
// decoder cannot resolve for Unity's custom tag handle. It never copies the
// body beyond the decoder's read buffer.
type unityNormalizer struct {
	body    string
	headers []unityHeader
	pos     int
	next    int
	pending string
	midLine bool
}

func (n *unityNormalizer) Read(p []byte) (int, error) {
	written := 0
	for written < len(p) {
		if n.pending != "" {
			copied := copy(p[written:], n.pending)
			n.pending = n.pending[copied:]
			written += copied
			continue
		}
		if n.pos >= len(n.body) {
			break
		}
		if !n.midLine && n.replaceLine() {
			continue
		}
		limit := min(len(n.body), n.pos+len(p)-written)
		chunk := n.body[n.pos:limit]
		if i := strings.IndexByte(chunk, '\n'); i >= 0 {
			chunk = chunk[:i+1]
		}
		copied := copy(p[written:], chunk)
		n.pos += copied
		written += copied
		n.midLine = n.body[n.pos-1] != '\n'
	}
	if written == 0 && len(p) > 0 {
		return 0, io.EOF
	}
	return written, nil
}

// replaceLine queues the replacement for a header or tag directive line that
// starts at the current position and reports whether it did.
func (n *unityNormalizer) replaceLine() bool {
	end := unityLineEnd(n.body, n.pos)
	lineBreak := ""
	if end < len(n.body) {
		lineBreak = "\n"
	}
	switch {
	case n.next < len(n.headers) && n.headers[n.next].line == n.pos:
		n.next++
		n.pending = "---" + lineBreak
	case strings.HasPrefix(n.body[n.pos:], unityTagPrefix):
		line := n.body[n.pos:end]
		keep := ""
		if i := strings.IndexByte(line, '\r'); i >= 0 {
			keep = line[i:]
		}
		n.pending = unityTagReplacement + keep + lineBreak
	default:
		return false
	}
	n.pos = min(end+1, len(n.body))
	return true
}

func analyzeUnityAssets(files []FileRecord, sources []unityFile, csharp ProjectSymbolFacts, codeSources ...[]csharpSource) (AssetIndexRecord, ProjectSymbolFacts) {
	index := AssetIndexRecord{SchemaVersion: 1, Nodes: []AssetNodeRecord{}, References: []AssetReferenceRecord{}, Diagnostics: []AssetDiagnosticRecord{}}
	facts := ProjectSymbolFacts{}
	byFile := map[string]FileRecord{}
	byGUID := map[string][]string{}
	guidByFile := map[string]string{}
	for _, file := range files {
		byFile[file.Path] = file
	}
	for _, source := range sources {
		if path.Ext(source.path) != ".meta" {
			continue
		}
		if source.invalidMeta {
			index.Diagnostics = append(index.Diagnostics, AssetDiagnosticRecord{File: source.path, Line: 1, Code: "unity_invalid_metadata", Message: "Unity metadata is not valid YAML"})
			continue
		}
		if source.guid == "" {
			continue
		}
		target := strings.TrimSuffix(source.path, ".meta")
		if _, exists := byFile[target]; exists {
			byGUID[source.guid] = append(byGUID[source.guid], target)
			guidByFile[target] = source.guid
		}
	}
	for _, targets := range byGUID {
		sort.Strings(targets)
		if len(targets) > 1 {
			for _, file := range targets {
				index.Diagnostics = append(index.Diagnostics, AssetDiagnosticRecord{File: file + ".meta", Line: 1, Code: "unity_duplicate_guid", Message: "GUID is assigned to multiple indexed assets"})
			}
		}
	}
	objects := map[string]AssetNodeRecord{}
	serialized := map[string]unitySerialized{}
	roots := map[string]AssetNodeRecord{}
	for _, file := range files {
		if file.Language != "unity" && guidByFile[file.Path] == "" {
			continue
		}
		if path.Ext(file.Path) == ".meta" {
			continue
		}
		node := AssetNodeRecord{ID: stableID("unity-asset", file.Path), File: file.Path, Line: 1, Language: "unity", Kind: "asset", Name: path.Base(file.Path), GUID: guidByFile[file.Path]}
		roots[file.Path] = node
		index.Nodes = append(index.Nodes, node)
	}
	for _, source := range sources {
		for _, compact := range source.objects {
			object := compact.node
			object.GUID = guidByFile[source.path]
			objects[source.path+"#"+object.LocalID] = object
			serialized[object.ID] = compact.serialized
			index.Nodes = append(index.Nodes, object)
			index.References = append(index.References, AssetReferenceRecord{From: roots[source.path].ID, To: object.ID, File: source.path, Line: object.Line, Property: "contains", Resolution: SymbolResolutionExact, Reason: "serialized object belongs to asset document"})
			index.References = append(index.References, compact.references...)
		}
		if source.invalidAsset {
			index.Diagnostics = append(index.Diagnostics, AssetDiagnosticRecord{File: source.path, Line: 1, Code: "unity_invalid_asset", Message: "Unity asset contains unsupported or malformed serialized YAML"})
		}
	}
	for i := range index.References {
		ref := &index.References[i]
		if ref.To != "" {
			continue
		}
		ref.Resolution = SymbolResolutionUnresolved
		targetFile := ref.File
		if ref.GUID != "" {
			targets := byGUID[strings.ToLower(ref.GUID)]
			if len(targets) > 1 {
				ref.Resolution = SymbolResolutionAmbiguous
				for _, target := range targets {
					ref.Candidates = append(ref.Candidates, roots[target].ID)
				}
				ref.Reason = "duplicate asset GUID"
				continue
			}
			if len(targets) == 0 {
				ref.Reason = "asset GUID is outside the indexed inventory or supplied by an external package"
				continue
			}
			targetFile = targets[0]
		}
		if object, ok := objects[targetFile+"#"+ref.LocalID]; ok {
			ref.To = object.ID
			ref.Resolution = SymbolResolutionExact
			ref.Reason = "serialized GUID and fileID identify an indexed object"
			continue
		}
		if ref.GUID != "" {
			if root, ok := roots[targetFile]; ok {
				ref.To = root.ID
				ref.Resolution = SymbolResolutionExact
				ref.Reason = "GUID identifies indexed asset; internal object is not decoded"
				continue
			}
		}
		ref.Reason = "local fileID does not identify a serialized object in this asset"
		index.Diagnostics = append(index.Diagnostics, AssetDiagnosticRecord{File: ref.File, Line: ref.Line, Code: "unity_missing_local_reference", Message: ref.Reason})
	}
	for _, node := range index.Nodes {
		qualified := node.File + "#" + node.LocalID
		if node.LocalID == "" {
			qualified = node.File
		}
		facts.Declarations = append(facts.Declarations, RichSymbolRecord{ID: node.ID, Name: node.Name, Kind: "asset", Language: "unity", File: node.File, Line: node.Line, QualifiedName: qualified, SourceLocation: sourceLocation(node.Line), Analyzer: "unity-serialized", Confidence: ConfidenceExact, Coverage: CoveragePartial, Limitations: []string{"serialized asset data only; no Unity runtime or rendered geometry evaluation"}})
	}
	nodesByID := map[string]AssetNodeRecord{}
	for _, node := range index.Nodes {
		nodesByID[node.ID] = node
	}
	for _, ref := range index.References {
		relation := RichRelationRecord{ID: stableID("unity-reference", ref.From, ref.Property, ref.LocalID, ref.GUID, fmt.Sprint(ref.Line)), From: ref.File, To: ref.GUID + "#" + ref.LocalID, Type: "uses_asset", Language: "unity", Analyzer: "unity-serialized", Line: ref.Line, SourceLocation: sourceLocation(ref.Line), FromSymbolID: ref.From, ToSymbolID: ref.To, Resolution: ref.Resolution, NonPromotable: ref.Resolution != SymbolResolutionExact, Confidence: "INFERRED", Reason: ref.Reason, CandidateSymbolIDs: ref.Candidates, TargetQualifiedName: ref.GUID + "#" + ref.LocalID}
		if node, ok := nodesByID[ref.To]; ok {
			relation.To = node.File
			relation.TargetQualifiedName = node.File
			if node.LocalID != "" {
				relation.TargetQualifiedName += "#" + node.LocalID
			}
		}
		if ref.Resolution == SymbolResolutionExact {
			relation.Internal = true
			relation.Confidence = "EXTRACTED"
			relation.ConfidenceScore = 1
		}
		facts.References = append(facts.References, relation)
		if strings.HasSuffix(ref.Property, "m_Script") && ref.Resolution == SymbolResolutionExact {
			for _, symbol := range csharp.Declarations {
				if symbol.File == relation.To && symbol.Kind == "class" && symbol.Name == strings.TrimSuffix(path.Base(symbol.File), ".cs") {
					script := relation
					script.ID = stableID("unity-script", ref.From, symbol.ID)
					script.ToSymbolID = symbol.ID
					script.TargetQualifiedName = symbol.QualifiedName
					script.Type = "uses_script"
					script.Reason = "Unity m_Script GUID identifies the C# MonoScript asset and matching class declaration"
					facts.References = append(facts.References, script)
				}
			}
		}
	}
	linkUnitySerializedCode(&index, &facts, serialized, csharp, codeSources...)
	sort.Slice(index.Nodes, func(i, j int) bool { return index.Nodes[i].ID < index.Nodes[j].ID })
	return index, facts
}

func unityScalar(node *yaml.Node, key string) string {
	if node.Kind != yaml.MappingNode {
		return ""
	}
	for i := 0; i+1 < len(node.Content); i += 2 {
		if node.Content[i].Value == key && node.Content[i+1].Kind == yaml.ScalarNode {
			return node.Content[i+1].Value
		}
	}
	return ""
}

// unityCallbacks mirrors the traversal of persistent UnityEvent calls so the
// decoded tree can be released before callbacks are linked to code.
func unityCallbacks(node *yaml.Node, prefix string, result *[]unityCallback) {
	switch node.Kind {
	case yaml.MappingNode:
		if name := unityScalar(node, "m_MethodName"); name != "" && strings.Contains(prefix, "m_PersistentCalls.m_Calls[") {
			*result = append(*result, unityCallback{prefix: prefix, method: name, mode: unityScalar(node, "m_Mode"), line: node.Line})
		}
		for i := 0; i+1 < len(node.Content); i += 2 {
			key := node.Content[i].Value
			if prefix != "" {
				key = prefix + "." + key
			}
			unityCallbacks(node.Content[i+1], key, result)
		}
	case yaml.SequenceNode:
		for i, child := range node.Content {
			unityCallbacks(child, fmt.Sprintf("%s[%d]", prefix, i), result)
		}
	}
}

func unityReferences(node *yaml.Node, prefix string, from AssetNodeRecord, result *[]AssetReferenceRecord) {
	if node.Kind == yaml.AliasNode {
		return
	}
	if node.Kind == yaml.MappingNode {
		fileID := unityScalar(node, "fileID")
		guid := unityScalar(node, "guid")
		if fileID != "" {
			if fileID == "0" || guid == "00000000000000000000000000000000" {
				return
			}
			*result = append(*result, AssetReferenceRecord{From: from.ID, File: from.File, Line: node.Line, Property: prefix, GUID: guid, LocalID: fileID})
			return
		}
		for i := 0; i+1 < len(node.Content); i += 2 {
			key := node.Content[i].Value
			if prefix != "" {
				key = prefix + "." + key
			}
			unityReferences(node.Content[i+1], key, from, result)
		}
	} else {
		for i, child := range node.Content {
			unityReferences(child, fmt.Sprintf("%s[%d]", prefix, i), from, result)
		}
	}
}
