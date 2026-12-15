package main

// Wires `orso serve` and `orso init` to the composed daemon (wails/server) and the projects port.

import (
	"github.com/Blaise1030/orso/wails/assistant"
	"github.com/Blaise1030/orso/wails/github"
	"github.com/Blaise1030/orso/wails/platform"
	"github.com/Blaise1030/orso/wails/projects"
	"github.com/Blaise1030/orso/wails/server"
	"github.com/Blaise1030/orso/wails/static"
)

func init() {
	NewDaemon = func(cfg Config) (Daemon, error) { return server.New(serverConfig(cfg)) }
	Init = func(dir string, force bool) (string, error) {
		return projects.Init(dir, force, projects.Assets{Template: static.Template, Integration: static.Integration,
			Skills: static.Skills, Schema: static.Schema}, server.SiteSettings())
	}
}

func serverConfig(c Config) server.Config {
	gh := c.Github
	return server.Config{
		Port: c.Port, Origin: c.Origin, ProjectsDir: c.ProjectsDir, NoAuth: c.NoAuth, Token: c.Token,
		AgentsConfig: c.AgentsConfig, UIURL: c.UIURL, Hostname: c.Hostname, HookExe: c.HookExe,
		SearchPath: c.SearchPath, RuntimeDir: c.RuntimeDir, RuntimeBaseURL: c.RuntimeBaseURL,
		RuntimeLock: c.RuntimeLock, RuntimeTarget: assistant.RuntimeTarget(c.RuntimeTarget), PluginsCatalogURL: c.PluginsCatalogURL, PluginsPublicKey: c.PluginsPublicKey,
		Version: platform.Version,
		Github: github.Config{ClientID: gh.ClientID, APIURL: gh.APIURL, WebURL: gh.WebURL, GitURL: gh.GitURL,
			GhPath: gh.GhPath, GitGlobalConfig: gh.GitGlobalConfig, GetCacheTTL: gh.GetCacheTTL},
	}
}
