// Package app holds app-wide identity and settings.
package app

const (
	// name is the app's display name, used for the application and its windows.
	name = "Codeograph"
	// description is a one-line summary of the app.
	description = "A developer productivity tools suite."
	// defaultVersion is the version of builds that don't set one.
	defaultVersion = "0.0.1-dev"
)

// version is the app's version. Release builds can set it with
//
//	go build -ldflags "-X github.com/ha-li/codeograph/internal/app.version=1.2.3"
var version = defaultVersion
