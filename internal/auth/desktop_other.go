//go:build !darwin

package auth

import "errors"

// DesktopImport holds raw session tokens + cookie imported from the local Slack app.
type DesktopImport struct {
	Tokens []string
	Cookie string
}

// ImportFromSlackDesktop is currently implemented for macOS.
func ImportFromSlackDesktop() (DesktopImport, error) {
	return DesktopImport{}, errors.New("--desktop import is only supported on macOS; use `slack-rex auth --curl`")
}
