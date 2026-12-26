package assistant

import (
	"embed"
	"slices"
	"strings"
)

// guides/index.md goes to every agent with its first message; the other files are topics it reads
// with `orso ctl guide <topic>`. A rule the agent must never break goes in the index.
//
//go:embed guides/*.md
var guideFiles embed.FS

func guide(name string) (string, bool) {
	b, err := guideFiles.ReadFile("guides/" + name + ".md")
	return strings.TrimSpace(string(b)), err == nil
}

// AgentGuide is what every guided agent is told.
func AgentGuide() string { g, _ := guide("index"); return g }

// GuideTopics are the topics `orso ctl guide` prints.
func GuideTopics() []string { return []string{"preview", "sync"} }

// GuideTopic is a topic's text, or false when there is no such topic.
func GuideTopic(name string) (string, bool) {
	if !slices.Contains(GuideTopics(), name) {
		return "", false
	}
	return guide(name)
}
