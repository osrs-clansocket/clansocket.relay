package assets

import "embed"

const (
	PageFile       = "insight.asset.html"
	DisclosureFile = "disclosure.asset.txt"
	AgentFile      = "insight.asset.txt"
	ProtocolFile   = "protocol.generated.json"
	ScriptsDir     = "dist"
)

//go:embed *.asset.* *.generated.* dist
var Files embed.FS
