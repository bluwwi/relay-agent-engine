package tools

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"github.com/google/uuid"
	"io/fs"
	"os"
	"path/filepath"
	"relay-agent-engine/internal/llm"
	"slices"
)

func Files(base string) []Tool {
	var out []Tool
	for _, name := range []string{"read_file", "write_file", "list_files"} {
		properties := map[string]any{"path": map[string]string{"type": "string"}}
		required := []string{"path"}
		if name == "write_file" {
			properties["content"] = map[string]string{"type": "string"}
			required = append(required, "content")
		}
		schema, _ := json.Marshal(map[string]any{"type": "object", "properties": properties, "required": required, "additionalProperties": false})
		out = append(out, Tool{Spec: llm.ToolSpec{Name: name, Description: name + " in this run's workspace", Schema: schema}, Repeatable: true, Execute: func(ctx context.Context, run string, raw json.RawMessage) (any, error) {
			var a struct {
				Path    string
				Content *string
			}
			if err := json.Unmarshal(raw, &a); err != nil {
				return nil, err
			}
			if name == "list_files" && a.Path == "" {
				a.Path = "."
			}
			if !fs.ValidPath(a.Path) || !filepath.IsLocal(filepath.FromSlash(a.Path)) {
				return nil, errors.New("invalid workspace path")
			}
			if _, err := uuid.Parse(run); err != nil {
				return nil, errors.New("invalid run ID")
			}
			if err := os.MkdirAll(base, 0700); err != nil {
				return nil, err
			}
			parent, err := os.OpenRoot(base)
			if err != nil {
				return nil, err
			}
			defer parent.Close()
			if err = parent.Mkdir(run, 0700); err != nil && !errors.Is(err, fs.ErrExist) {
				return nil, err
			}
			info, err := parent.Lstat(run)
			if err != nil || !info.IsDir() {
				return nil, errors.New("invalid workspace directory")
			}
			root, err := parent.OpenRoot(run)
			if err != nil {
				return nil, err
			}
			defer root.Close()
			path := filepath.FromSlash(a.Path)
			switch name {
			case "read_file":
				b, err := root.ReadFile(path)
				return map[string]string{"content": string(b)}, err
			case "list_files":
				f, err := root.Open(path)
				if err != nil {
					return nil, err
				}
				defer f.Close()
				entries, err := f.ReadDir(-1)
				if err != nil {
					return nil, err
				}
				names := make([]string, 0, len(entries))
				for _, e := range entries {
					names = append(names, e.Name())
				}
				slices.Sort(names)
				return names, nil
			default:
				if a.Content == nil {
					return nil, fmt.Errorf("missing file content")
				}
				dir := filepath.Dir(path)
				if err := root.MkdirAll(dir, 0700); err != nil {
					return nil, err
				}
				tmp := filepath.Join(dir, ".relay-"+uuid.NewString())
				f, err := root.OpenFile(tmp, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0600)
				if err != nil {
					return nil, err
				}
				defer root.Remove(tmp)
				_, err = f.WriteString(*a.Content)
				closeErr := f.Close()
				if err != nil {
					return nil, err
				}
				if closeErr != nil {
					return nil, closeErr
				}
				if err = root.Rename(tmp, path); err != nil {
					return nil, err
				}
				return map[string]string{"path": a.Path}, nil
			}
		}})
	}
	return out
}
