package tools

import (
	"context"
	"encoding/json"
	"github.com/google/uuid"
	"os"
	"path/filepath"
	"testing"
)

func TestWorkspaceIsolation(t *testing.T) {
	base := t.TempDir()
	run := uuid.NewString()
	tools := Files(base)
	exec := func(id, name, path string) (any, error) {
		args, _ := json.Marshal(map[string]string{"path": path, "content": "saved"})
		for _, tool := range tools {
			if tool.Spec.Name == name {
				return tool.Execute(context.Background(), id, args)
			}
		}
		panic(name)
	}
	if _, err := exec(run, "write_file", "nested/report"); err != nil {
		t.Fatal(err)
	}
	if v, err := exec(run, "read_file", "nested/report"); err != nil || v.(map[string]string)["content"] != "saved" {
		t.Fatalf("read=%v %v", v, err)
	}
	if _, err := exec(uuid.NewString(), "read_file", "nested/report"); err == nil {
		t.Fatal("different run read file")
	}
	if _, err := exec(run, "write_file", "../outside"); err == nil {
		t.Fatal("relative escape accepted")
	}
	outside := t.TempDir()
	if err := os.Symlink(outside, filepath.Join(base, run, "link")); err != nil {
		t.Skipf("symlink unavailable: %v", err)
	}
	if _, err := exec(run, "write_file", "link/report"); err == nil {
		t.Fatal("symlink escape accepted")
	}
	if _, err := os.Stat(filepath.Join(outside, "report")); !os.IsNotExist(err) {
		t.Fatalf("outside file: %v", err)
	}
}
