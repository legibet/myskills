package core

import "testing"

func TestCopyLossWarning(t *testing.T) {
	tests := []struct {
		name  string
		lines []string
		want  string
	}{
		{
			name:  "nil lines",
			lines: nil,
			want:  "",
		},
		{
			name:  "empty lines",
			lines: []string{},
			want:  "",
		},
		{
			name:  "single line",
			lines: []string{"~/proj/.claude/skills/review"},
			want:  "These copies have local changes that will be lost:\n~/proj/.claude/skills/review",
		},
		{
			name:  "multiple indented lines",
			lines: []string{"  .agents/skills/review", "  .claude/skills/review"},
			want:  "These copies have local changes that will be lost:\n  .agents/skills/review\n  .claude/skills/review",
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			if got := CopyLossWarning(tc.lines); got != tc.want {
				t.Errorf("CopyLossWarning(%v) = %q, want %q", tc.lines, got, tc.want)
			}
		})
	}
}
