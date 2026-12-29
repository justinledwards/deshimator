package policy

import _ "embed"

//go:embed policy-22.bin
var pretrained []byte

// Default decodes the frozen full model. Share the returned read-only
// model between requests. Calls to Reconstruct use independent state.
func Default() (Model, error) { return Decode(pretrained) }
