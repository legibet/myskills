package core

import (
	"slices"
	"testing"
)

func TestEnablementCopies(t *testing.T) {
	sharedCopy := Placement{
		Path:   "/proj/.agents/skills/review",
		Name:   "review",
		Agents: []string{"universal", "cursor"},
		Kind:   KindCopy,
		Skill:  "review",
	}
	claudeCopy := Placement{
		Path:   "/proj/.claude/skills/review",
		Name:   "review",
		Agents: []string{"claude-code"},
		Kind:   KindCopy,
		Skill:  "review",
	}
	codexLink := Placement{
		Path:   "/proj/.codex/skills/review",
		Name:   "review",
		Agents: []string{"codex"},
		Kind:   KindLink,
		Skill:  "review",
	}
	brokenLink := Placement{
		Path:   "/proj/.windsurf/skills/review",
		Name:   "review",
		Agents: []string{"windsurf"},
		Kind:   KindBroken,
		Skill:  "review",
	}

	mixed := Enablement{
		Skill:      "review",
		Name:       "review",
		Mode:       Mixed,
		Placements: []Placement{sharedCopy, claudeCopy, codexLink, brokenLink},
	}

	placementPaths := func(pls []Placement) []string {
		out := make([]string, len(pls))
		for i, p := range pls {
			out[i] = p.Path
		}
		return out
	}

	tests := []struct {
		name   string
		en     Enablement
		agents []string
		want   []string
	}{
		{
			name:   "nil agents returns all copies",
			en:     mixed,
			agents: nil,
			want:   []string{sharedCopy.Path, claudeCopy.Path},
		},
		{
			name:   "empty non-nil agents returns none",
			en:     mixed,
			agents: []string{},
			want:   []string{},
		},
		{
			name:   "non-matching agents returns none",
			en:     mixed,
			agents: []string{"opencode", "codex", "windsurf"},
			want:   []string{},
		},
		{
			name:   "shared directory matches single agent",
			en:     mixed,
			agents: []string{"cursor"},
			want:   []string{sharedCopy.Path},
		},
		{
			name:   "shared directory matches multiple agents once",
			en:     mixed,
			agents: []string{"universal", "cursor"},
			want:   []string{sharedCopy.Path},
		},
		{
			name:   "subset including link and copy returns only matching copy",
			en:     mixed,
			agents: []string{"codex", "claude-code"},
			want:   []string{claudeCopy.Path},
		},
		{
			name:   "links only returns none",
			en:     Enablement{Skill: "review", Mode: Link, Placements: []Placement{codexLink}},
			agents: nil,
			want:   []string{},
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			got := placementPaths(tc.en.Copies(tc.agents))
			if !slices.Equal(got, tc.want) {
				t.Errorf("Copies(%v) = %v, want %v", tc.agents, got, tc.want)
			}
		})
	}
}
