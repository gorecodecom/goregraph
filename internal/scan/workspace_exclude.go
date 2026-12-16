package scan

import (
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strings"

	"go.yaml.in/yaml/v3"
)

// workspaceExcludes accepts literal paths only. A workspace configuration
// must not turn a directory of repositories into a single project.
func workspaceExcludes(root string) ([]string, error) {
	body, err := os.ReadFile(filepath.Join(root, ".goregraph-workspace.yml"))
	if os.IsNotExist(err) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	var document yaml.Node
	if err := yaml.Unmarshal(body, &document); err != nil {
		// Only a standalone optional setting can safely degrade without
		// interpreting the rest of a malformed document as project selection.
		line := strings.TrimSpace(string(body))
		if strings.HasPrefix(line, "api_specifications: ") && !strings.ContainsAny(line, "\r\n\u0085\u2028\u2029") {
			return nil, nil
		}
		return nil, fmt.Errorf("invalid workspace configuration")
	}
	if len(document.Content) == 0 {
		return nil, nil
	}
	mapping := document.Content[0]
	if mapping.Kind != yaml.MappingNode && mapping.Tag != "!!null" {
		return nil, fmt.Errorf("workspace configuration must be a mapping")
	}
	var list *yaml.Node
	for i := 0; i+1 < len(mapping.Content); i += 2 {
		if mapping.Content[i].Value == "exclude" {
			if list != nil {
				return nil, fmt.Errorf("duplicate workspace exclude list")
			}
			list = mapping.Content[i+1]
		}
	}
	if list == nil {
		return nil, nil
	}
	if list.Kind != yaml.SequenceNode {
		return nil, fmt.Errorf("workspace exclude must be a list of relative paths")
	}
	var paths []string
	for _, entry := range list.Content {
		path := strings.TrimSuffix(entry.Value, "/")
		if entry.Kind != yaml.ScalarNode || entry.Tag != "!!str" || !fs.ValidPath(path) || path == "." || strings.ContainsAny(path, "\\:*?[]") {
			return nil, fmt.Errorf("invalid workspace exclude path on line %d", entry.Line)
		}
		paths = append(paths, path)
	}
	return paths, nil
}
