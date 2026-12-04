package skill

import "testing"

func TestParseGitHubSkillURL(t *testing.T) {
	tests := []struct {
		name   string
		raw    string
		owner  string
		repo   string
		ref    string
		subdir string
		ok     bool
	}{
		{name: "repo root", raw: "https://github.com/anthropics/skills", owner: "anthropics", repo: "skills", ok: true},
		{name: "repo root with git suffix", raw: "https://github.com/anthropics/skills.git", owner: "anthropics", repo: "skills", ok: true},
		{name: "bare url", raw: "github.com/anthropics/skills", owner: "anthropics", repo: "skills", ok: true},
		{name: "branch", raw: "https://github.com/anthropics/skills/tree/main", owner: "anthropics", repo: "skills", ref: "main", ok: true},
		{name: "branch subdir", raw: "https://github.com/anthropics/skills/tree/main/skills/pdf", owner: "anthropics", repo: "skills", ref: "main", subdir: "skills/pdf", ok: true},
		{name: "wrong host", raw: "https://gitlab.com/anthropics/skills", ok: false},
		{name: "missing repo", raw: "https://github.com/anthropics", ok: false},
		{name: "blob path", raw: "https://github.com/anthropics/skills/blob/main/SKILL.md", ok: false},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			owner, repo, ref, subdir, err := parseGitHubSkillURL(test.raw)
			if (err == nil) != test.ok {
				t.Fatalf("ok = %v, err = %v", test.ok, err)
			}
			if !test.ok {
				return
			}
			if owner != test.owner || repo != test.repo || ref != test.ref || subdir != test.subdir {
				t.Fatalf("got %q/%q ref=%q subdir=%q, want %q/%q ref=%q subdir=%q",
					owner, repo, ref, subdir, test.owner, test.repo, test.ref, test.subdir)
			}
		})
	}
}
