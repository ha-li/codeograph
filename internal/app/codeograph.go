package app

import (
	"io/fs"
	"os"
	"path/filepath"

	extracttile "github.com/ha-li/codeograph/internal/extract/tile"
	importtile "github.com/ha-li/codeograph/internal/importer/tile"
	simplifytile "github.com/ha-li/codeograph/internal/simplify/tile"
	"github.com/wailsapp/wails/v3/pkg/application"
)

// Codeograph is the application. It owns the Wails application and its main
// window; Wails stays an implementation detail behind its methods.
type Codeograph struct {
	wails *application.App
}

// New builds the application and its main window. assets holds the built
// frontend (frontend/dist).
func New(assets fs.FS) *Codeograph {
	c := &Codeograph{}
	// Each stage hands its result to the next: import -> extract ->
	// simplify.
	simplification, setGraph := simplifytile.New()
	extraction, setRepo := extracttile.New(setGraph)
	imports := importtile.New(c.cacheDir(), c.chooseFolder, setRepo)

	c.wails = application.New(application.Options{
		Name:        c.Name(),
		Description: c.Description(),
		Services: []application.Service{
			application.NewService(&AppTile{app: c}),
			application.NewService(imports),
			application.NewService(extraction),
			application.NewService(simplification),
		},
		Assets: application.AssetOptions{
			Handler: application.AssetFileServerFS(assets),
		},
		Mac: application.MacOptions{
			ApplicationShouldTerminateAfterLastWindowClosed: true,
		},
	})

	c.newMainWindow()
	return c
}

// cacheDir is the app's folder for data it can recreate, such as clones:
// a folder named after the app in the user's cache folder, which the OS may
// clear. Each feature keeps its own subfolder inside it.
func (c *Codeograph) cacheDir() string {
	base, err := os.UserCacheDir()
	if err != nil {
		base = os.TempDir()
	}
	return filepath.Join(base, c.Name())
}

// chooseFolder opens the native folder picker. It returns "" if the user
// cancels.
func (c *Codeograph) chooseFolder() (string, error) {
	return c.wails.Dialog.OpenFile().
		SetTitle("Choose a repository folder").
		CanChooseDirectories(true).
		CanChooseFiles(false).
		CanCreateDirectories(false).
		PromptForSingleSelection()
}

// newMainWindow opens the main window.
func (c *Codeograph) newMainWindow() {
	c.wails.Window.NewWithOptions(application.WebviewWindowOptions{
		Title: c.Name(),
		// Window sized to the golden ratio (1000 / 618 ≈ 1.618).
		Width:  1000,
		Height: 618,
		Mac: application.MacWindow{
			InvisibleTitleBarHeight: 50,
			Backdrop:                application.MacBackdropTranslucent,
			TitleBar:                application.MacTitleBarHiddenInset,
		},
		// Translucent window: the ice blue tint comes from the page's CSS
		// (.bg in frontend/public/style.css), layered over the blurred desktop.
		BackgroundType:   application.BackgroundTypeTranslucent,
		BackgroundColour: application.NewRGBA(0, 0, 0, 0),
		Windows: application.WindowsWindow{
			BackdropType: application.Acrylic,
		},
		Linux: application.LinuxWindow{
			WindowIsTranslucent: true,
		},
		URL: "/",
	})
}

// Run runs the application. It blocks until the application exits.
func (c *Codeograph) Run() error {
	return c.wails.Run()
}

// Name returns the app's display name.
func (c *Codeograph) Name() string {
	return name
}

// Description returns a one-line summary of the app.
func (c *Codeograph) Description() string {
	return description
}

// Version returns the app's version: defaultVersion unless the build set one.
func (c *Codeograph) Version() string {
	return version
}
