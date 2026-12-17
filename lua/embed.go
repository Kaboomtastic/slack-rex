package rexembed

import _ "embed"

// SlackLua is the embedded Rex Lua integration module installed by `slack-rex rex-install`.
//
//go:embed slack.lua
var SlackLua string
