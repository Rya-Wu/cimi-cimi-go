package main

import (
	"regexp"
	"strings"
)

var (
	planLink     = regexp.MustCompile(`\[([^\]]+)\]\([^)]*\)`)
	planImage    = regexp.MustCompile(`!\[([^\]]*)\]\([^)]*\)`)
	planHeading  = regexp.MustCompile(`^#{1,6}\s*`)
	planEmphasis = regexp.MustCompile(`(\*\*|__|\*|_)`)
	planCode     = regexp.MustCompile("`+")
)

// planReviewSummary returns the first visible line and, when it differs, the
// first paragraph. Markup used for presentation is removed.
func planReviewSummary(plan string) (title, description string) {
	plan = strings.ReplaceAll(plan, "\r\n", "\n")
	var blocks []string
	var cur []string
	flush := func() {
		if len(cur) == 0 {
			return
		}
		blocks = append(blocks, strings.Join(cur, " "))
		cur = nil
	}
	for _, line := range strings.Split(plan, "\n") {
		if strings.TrimSpace(line) == "" {
			flush()
			continue
		}
		cur = append(cur, strings.TrimSpace(line))
	}
	flush()
	if len(blocks) == 0 {
		return "", ""
	}
	title = planPlain(blocks[0])
	for _, block := range blocks {
		if planHeading.MatchString(strings.TrimSpace(block)) {
			continue
		}
		paragraph := planPlain(block)
		if paragraph != "" && paragraph != title {
			description = paragraph
		}
		break
	}
	return title, description
}

func planPlain(block string) string {
	text := planHeading.ReplaceAllString(block, "")
	text = planImage.ReplaceAllString(text, "$1")
	text = planLink.ReplaceAllString(text, "$1")
	text = planCode.ReplaceAllString(text, "")
	text = planEmphasis.ReplaceAllString(text, "")
	return strings.Join(strings.Fields(text), " ")
}
