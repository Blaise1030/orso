package chat

import (
	"regexp"
	"strings"
)

var (
	// What the app adds around the typed words: web/src/modules/chat/pageContext.ts and attachments.ts.
	pageContext    = regexp.MustCompile(`(?s)\[page-context\]\n.*?\n\[/page-context\](?:\n|$)`)
	attachments    = regexp.MustCompile(`(?:(?:^|\n)(?:\\ |\S)*/attachments/[0-9a-f]{16}\.(?:png|jpg|gif|webp|pdf|txt|md|csv|json))+$`)
	attachedIntros = regexp.MustCompile(`^Please review the attached files?:$`)
)

// draftName is what a draft is called after a message: its first 6 typed words, at most 40
// characters, "…" when cut; "" without any. The app names drafts it starts the same way:
// chatDraftName in web/src/modules/changes/onDraft.ts.
func draftName(message string) string {
	typed := strings.TrimSpace(pageContext.ReplaceAllString(message, ""))
	if rest := attachments.ReplaceAllString(typed, ""); rest != typed {
		typed = attachedIntros.ReplaceAllString(rest, "")
	}
	words := strings.Fields(typed)
	name := []rune(strings.Join(words[:min(6, len(words))], " "))
	if len(words) <= 6 && len(name) <= 40 {
		return string(name)
	}
	return strings.TrimSpace(string(name[:min(39, len(name))])) + "…"
}

// answered is the message the last finished turn answered: a follow-up may have been sent since.
func answered(history []Chunk) string {
	ended := false
	for i := len(history) - 1; i >= 0; i-- {
		switch c := history[i]; {
		case c.Type == TurnEnd:
			ended = true
		case c.Type == UserText && ended:
			return c.Text
		}
	}
	return ""
}
