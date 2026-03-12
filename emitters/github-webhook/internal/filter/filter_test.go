package filter

import "testing"

func TestParse(t *testing.T) {
	cases := []struct {
		name  string
		input string
		want  Ruleset
	}{
		{
			name:  "empty string",
			input: "",
			want:  nil,
		},
		{
			name:  "single rule",
			input: "member:added",
			want:  Ruleset{{Event: "member", Action: "added"}},
		},
		{
			name:  "multiple rules",
			input: "member:added,member:removed,repository:edited",
			want: Ruleset{
				{Event: "member", Action: "added"},
				{Event: "member", Action: "removed"},
				{Event: "repository", Action: "edited"},
			},
		},
		{
			name:  "wildcard action",
			input: "branch_protection_rule:*",
			want:  Ruleset{{Event: "branch_protection_rule", Action: "*"}},
		},
		{
			name:  "whitespace trimmed",
			input: " member:added , repository:edited ",
			want: Ruleset{
				{Event: "member", Action: "added"},
				{Event: "repository", Action: "edited"},
			},
		},
		{
			name:  "entry missing colon is skipped",
			input: "badentry,member:added",
			want:  Ruleset{{Event: "member", Action: "added"}},
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got := Parse(tc.input)
			if len(got) != len(tc.want) {
				t.Fatalf("Parse(%q) returned %d rules, want %d", tc.input, len(got), len(tc.want))
			}
			for i, r := range got {
				if r != tc.want[i] {
					t.Errorf("rule[%d] = %+v, want %+v", i, r, tc.want[i])
				}
			}
		})
	}
}

func TestMatch(t *testing.T) {
	rules := Parse("branch_protection_rule:created,branch_protection_rule:edited,member:*,repository:edited")

	cases := []struct {
		event  string
		action string
		want   bool
	}{
		{"branch_protection_rule", "created", true},
		{"branch_protection_rule", "edited", true},
		{"branch_protection_rule", "deleted", false},
		{"member", "added", true},
		{"member", "removed", true},
		{"member", "anything", true},
		{"repository", "edited", true},
		{"repository", "deleted", false},
		{"push", "created", false},
		{"", "", false},
	}

	for _, tc := range cases {
		got := rules.Match(tc.event, tc.action)
		if got != tc.want {
			t.Errorf("Match(%q, %q) = %v, want %v", tc.event, tc.action, got, tc.want)
		}
	}
}

func TestMatchEmptyRuleset(t *testing.T) {
	var rs Ruleset
	if rs.Match("member", "added") {
		t.Error("empty ruleset should match nothing")
	}
}
