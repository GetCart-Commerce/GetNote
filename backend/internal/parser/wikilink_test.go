package parser

import "testing"

func TestSlugify(t *testing.T) {
	cases := []struct {
		in   string
		want string
	}{
		{"Project Roadmap", "project-roadmap"},
		{"  Hello, World!! 2026 ", "hello-world-2026"},
		{"CRDT & Sync --- Design", "crdt-sync-design"},
		{"", "untitled"},
		{"---", "untitled"},
	}
	for _, tc := range cases {
		if got := Slugify(tc.in); got != tc.want {
			t.Errorf("Slugify(%q) = %q, want %q", tc.in, got, tc.want)
		}
	}
}

func TestExtractWikilinks(t *testing.T) {
	md := "# Notes\n" +
		"See [[Architecture Overview]] and [[CRDT Design|CRDT spec]].\n" +
		"Duplicate: [[architecture overview]] should be deduped.\n" +
		"Inline code `[[Ignored Inline]]` is skipped.\n" +
		"```md\n" +
		"[[Ignored Fenced]]\n" +
		"```\n" +
		"After fence: [[Backlinks Engine]].\n"

	got := ExtractWikilinks(md)
	if len(got) != 3 {
		t.Fatalf("expected 3 wikilinks, got %d: %+v", len(got), got)
	}
	if got[0].TargetSlug != "architecture-overview" || got[0].Alias != "" {
		t.Errorf("unexpected link[0]: %+v", got[0])
	}
	if got[1].TargetSlug != "crdt-design" || got[1].Alias != "CRDT spec" {
		t.Errorf("unexpected link[1]: %+v", got[1])
	}
	if got[2].TargetSlug != "backlinks-engine" {
		t.Errorf("unexpected link[2]: %+v", got[2])
	}
}
