package askengine

import (
	"context"
	"regexp"
)

var npcQuestsTurnInPatterns = []*regexp.Regexp{
	regexp.MustCompile(`(?i)^what\s+quests?\s+ends?\s+at\s+(.+?)\s*[?.!]*$`),
	regexp.MustCompile(`(?i)^quests?\s+to\s+turn\s+in\s+to\s+(.+?)\s*[?.!]*$`),
	regexp.MustCompile(`(?i)^quests?\s+turn\s+in\s+(.+?)\s*[?.!]*$`),
	regexp.MustCompile(`(?i)^quests?\s+(.+?)\s+ends\s*[?.!]*$`),
}

func npcQuestsTurnInNaturalAnswer(ctx context.Context, store Store, target string) Response {
	resp := npcQuestsGivenAnswer(ctx, store, target)
	if resp.Status == "answered" || resp.Status == "partial" {
		resp.Fields["mode"] = "turn_in"
	}
	return resp
}
