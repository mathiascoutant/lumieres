// Package config holds the show shipped with the project: fixtures, scenes, stage
// and settings. A computer that has none yet starts from it.
package config

import _ "embed"

// Show is a copy of data/show.json.
//
//go:embed show.json
var Show []byte
