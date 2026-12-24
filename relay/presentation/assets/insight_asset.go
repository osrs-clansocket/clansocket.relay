package assets

import "embed"

const (
	PageFile       = "insight.asset.html"
	DisclosureFile = "disclosure.asset.txt"
	ProtocolFile   = "protocol.asset.json"
	ScriptsDir     = "dist"
)

//go:embed *.asset.* dist
var Files embed.FS
