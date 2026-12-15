package platform

// Version is the one version for the daemon, the CLI and agents' clientInfo; set at build time:
// -ldflags "-X github.com/Blaise1030/orso/wails/platform.Version=$(jq -r .version package.json)"
var Version = "dev"
