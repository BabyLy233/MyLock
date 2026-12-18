// Package resources embeds the project's own app icon for the native
// interface, so the sidebar brand shows the same artwork as the application
// icon. Mygo leaves Go source files in resources/ out of the packaged app.
package resources

import _ "embed"

// Icon is the project's app icon as PNG bytes.
//
//go:embed icon.png
var Icon []byte
