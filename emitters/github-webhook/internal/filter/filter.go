package filter

import "strings"

// Rule represents an allowlist entry of the form "event:action".
// A wildcard action "*" matches any action.
type Rule struct {
	Event  string
	Action string
}

// Ruleset holds a parsed set of forward rules.
type Ruleset []Rule

// Parse parses a comma-separated list of "event:action" pairs into a Ruleset.
// Example input: "branch_protection_rule:created,member:added,repository:*"
func Parse(raw string) Ruleset {
	var rules Ruleset
	for _, part := range strings.Split(raw, ",") {
		part = strings.TrimSpace(part)
		if part == "" {
			continue
		}
		idx := strings.Index(part, ":")
		if idx < 0 {
			continue
		}
		rules = append(rules, Rule{
			Event:  strings.TrimSpace(part[:idx]),
			Action: strings.TrimSpace(part[idx+1:]),
		})
	}
	return rules
}

// Match reports whether the given GitHub event type and action satisfy any rule
// in the ruleset. A rule action of "*" matches any action value.
func (rs Ruleset) Match(event, action string) bool {
	for _, r := range rs {
		if r.Event != event {
			continue
		}
		if r.Action == "*" || r.Action == action {
			return true
		}
	}
	return false
}
