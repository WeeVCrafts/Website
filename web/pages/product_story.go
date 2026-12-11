package pages

import "strings"

func productStoryPreview(story string) string {
	words := strings.Fields(story)
	const maxWords = 38
	if len(words) <= maxWords {
		return strings.Join(words, " ")
	}
	return strings.Join(words[:maxWords], " ") + "…"
}
