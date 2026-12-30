package parser

import (
	"strings"
	"unicode"
)

// Wikilink represents a parsed [[Target]] or [[Target|Alias]] reference.
type Wikilink struct {
	TargetTitle string `json:"target_title"`
	TargetSlug  string `json:"target_slug"`
	Alias       string `json:"alias"`
}

// Slugify converts a note title into a canonical lowercase kebab-case slug.
func Slugify(input string) string {
	input = strings.TrimSpace(strings.ToLower(input))
	if input == "" {
		return "untitled"
	}
	var b strings.Builder
	prevDash := false
	for _, r := range input {
		if unicode.IsLetter(r) || unicode.IsDigit(r) {
			b.WriteRune(r)
			prevDash = false
		} else if !prevDash && b.Len() > 0 {
			b.WriteByte('-')
			prevDash = true
		}
	}
	out := strings.Trim(b.String(), "-")
	if out == "" {
		return "untitled"
	}
	return out
}

// ExtractWikilinks parses [[Target]] and [[Target|Alias]] references outside
// fenced code blocks (```) and inline code spans (`). Duplicate target slugs
// are deduplicated while preserving first-seen order.
func ExtractWikilinks(markdown string) []Wikilink {
	lines := strings.Split(markdown, "\n")
	inFence := false
	seen := make(map[string]struct{})
	var links []Wikilink

	for _, line := range lines {
		trimmed := strings.TrimSpace(line)
		if strings.HasPrefix(trimmed, "```") {
			inFence = !inFence
			continue
		}
		if inFence {
			continue
		}

		inInlineCode := false
		for i := 0; i < len(line); i++ {
			if line[i] == '`' {
				inInlineCode = !inInlineCode
				continue
			}
			if inInlineCode {
				continue
			}
			if i+1 < len(line) && line[i] == '[' && line[i+1] == '[' {
				end := strings.Index(line[i+2:], "]]")
				if end == -1 {
					break
				}
				raw := strings.TrimSpace(line[i+2 : i+2+end])
				i = i + 2 + end + 1 // advance past ']]'
				if raw == "" || strings.ContainsAny(raw, "[]") {
					continue
				}

				targetTitle := raw
				alias := ""
				if pipeIdx := strings.IndexByte(raw, '|'); pipeIdx >= 0 {
					targetTitle = strings.TrimSpace(raw[:pipeIdx])
					alias = strings.TrimSpace(raw[pipeIdx+1:])
				}
				if targetTitle == "" {
					continue
				}

				slug := Slugify(targetTitle)
				if _, ok := seen[slug]; ok {
					continue
				}
				seen[slug] = struct{}{}
				links = append(links, Wikilink{
					TargetTitle: targetTitle,
					TargetSlug:  slug,
					Alias:       alias,
				})
			}
		}
	}

	return links
}
