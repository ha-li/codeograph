package tile

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"testing"

	"github.com/ha-li/codeograph/internal/pipeline"
)

func TestTileRunsThePipeline(t *testing.T) {
	root := t.TempDir()
	if err := os.WriteFile(filepath.Join(root, "main.go"), []byte("package main\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	picked := 0
	tile := New(t.TempDir(), func() (string, error) { picked++; return root, nil })

	folder, err := tile.ChooseFolder()
	if err != nil || folder != root || picked != 1 {
		t.Fatalf("ChooseFolder = %q, %v", folder, err)
	}
	if _, err := tile.ImportFolder(context.Background(), folder); err != nil {
		t.Fatal(err)
	}
	snap, err := tile.Extract(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if snap.Diagram == nil || len(snap.Diagram.Components) != 1 {
		t.Errorf("diagram = %+v, want one component", snap.Diagram)
	}
	if got := tile.Snapshot(); got.Revision != snap.Revision {
		t.Errorf("Snapshot revision = %d, want %d", got.Revision, snap.Revision)
	}

	if err := tile.ServiceShutdown(); err != nil {
		t.Fatal(err)
	}
	if _, err := tile.SetDetail(1); !errors.Is(err, pipeline.ErrClosed) {
		t.Errorf("after shutdown = %v, want ErrClosed", err)
	}
}
