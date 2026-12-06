package app

// AppTile is the Wails service that gives the frontend the app's identity:
// its name and version. Wails exposes every exported method to JavaScript, so
// keep it to read-only values.
type AppTile struct {
	app *Codeograph
}

// Name returns the app's display name.
func (s *AppTile) Name() string {
	return s.app.Name()
}

// Version returns the app's version, as stamped into the build.
func (s *AppTile) Version() string {
	return s.app.Version()
}
