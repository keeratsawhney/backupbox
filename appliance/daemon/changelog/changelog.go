// Package changelog embeds the changelog of this OS so the update screen can compare it with the
// one of a newer release ("What's new").
package changelog

import _ "embed"

// Text is CHANGELOG.md.
//
//go:embed CHANGELOG.md
var Text string
