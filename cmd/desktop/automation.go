//go:build automation

package main

// Lets scripts/repo-images.sh press the captured app's controls, over the
// socket MYGO_AUTOMATION names; no release has the tag.
import _ "github.com/egoist/mygo/plugins/automation"
