// Package tile is the diagram pipeline's Wails service: the methods the
// frontend calls to run the pipeline. Each step returns a Snapshot of the
// whole run, so the frontend only shows what the session decided.
//
// The pipeline logic lives in pipeline.Session; the tile adds the folder
// picker and keeps Session.Close out of the frontend's reach (Wails calls
// ServiceShutdown instead).
//
// It has no Wails dependency. Wails passes each call a context that is
// cancelled when the frontend cancels the call.
package tile

import (
	"context"

	"github.com/ha-li/codeograph/internal/pipeline"
)

// PipelineTile runs the diagram pipeline for the frontend.
type PipelineTile struct {
	session      *pipeline.Session
	chooseFolder func() (string, error)
}

// New returns a PipelineTile whose session keeps clones in cacheDir, the
// app's folder for data it can recreate. chooseFolder opens a folder picker
// and returns the chosen path, or "" if cancelled.
func New(cacheDir string, chooseFolder func() (string, error)) *PipelineTile {
	return &PipelineTile{session: pipeline.New(cacheDir), chooseFolder: chooseFolder}
}

// ChooseFolder opens the folder picker and returns the chosen path, or ""
// if the user cancelled.
func (t *PipelineTile) ChooseFolder() (string, error) {
	return t.chooseFolder()
}

// ImportFolder imports the repository in a local folder.
func (t *PipelineTile) ImportFolder(ctx context.Context, folder string) (pipeline.Snapshot, error) {
	return t.session.ImportFolder(ctx, folder)
}

// ImportURL clones the repository at rawURL, optionally at a branch, and
// imports it.
func (t *PipelineTile) ImportURL(ctx context.Context, rawURL, branch string) (pipeline.Snapshot, error) {
	return t.session.ImportURL(ctx, rawURL, branch)
}

// Extract reads the imported repository's dependency graph and simplifies
// it at the automatic detail level.
func (t *PipelineTile) Extract(ctx context.Context) (pipeline.Snapshot, error) {
	return t.session.Extract(ctx)
}

// SetDetail simplifies the graph at a detail level; 0 is automatic.
func (t *PipelineTile) SetDetail(detail int) (pipeline.Snapshot, error) {
	return t.session.SetDetail(detail)
}

// Move records where the user put a box in the drawing.
func (t *PipelineTile) Move(id string, x, y float64) error {
	return t.session.Move(id, x, y)
}

// Merge joins boxes into one.
func (t *PipelineTile) Merge(ids []string) (pipeline.Snapshot, error) {
	return t.session.Merge(ids)
}

// Split undoes the merge that made a box.
func (t *PipelineTile) Split(id string) (pipeline.Snapshot, error) {
	return t.session.Split(id)
}

// ResetLayout forgets where the user moved boxes.
func (t *PipelineTile) ResetLayout() (pipeline.Snapshot, error) {
	return t.session.ResetLayout()
}

// Snapshot returns the current run, such as when the page opens again.
func (t *PipelineTile) Snapshot() pipeline.Snapshot {
	return t.session.Snapshot()
}

// ServiceShutdown cancels any running step and deletes the clone, if any.
// Wails calls it when the app exits, and keeps it out of the frontend
// bindings.
func (t *PipelineTile) ServiceShutdown() error {
	return t.session.Close()
}
