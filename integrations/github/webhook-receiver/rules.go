package main

import (
	"fmt"
	"strings"
)

const actionWildcard = "*"
const actionNone = "__none__"

var defaultRules = []string{
	"branch_protection_rule:created",
	"branch_protection_rule:edited",
	"branch_protection_rule:deleted",
	"member:added",
	"member:removed",
	"repository:edited",
}

type RuleSet map[string]map[string]struct{}

func DefaultRuleSet() RuleSet {
	rules, _ := ParseRuleSet(strings.Join(defaultRules, ","))
	return rules
}

func ParseRuleSet(raw string) (RuleSet, error) {
	result := RuleSet{}
	for _, entry := range strings.Split(raw, ",") {
		rule := strings.TrimSpace(entry)
		if rule == "" {
			continue
		}
		parts := strings.Split(rule, ":")
		if len(parts) != 2 {
			return nil, fmt.Errorf("invalid rule %q", rule)
		}
		event := strings.TrimSpace(parts[0])
		action := strings.TrimSpace(parts[1])
		if event == "" || action == "" {
			return nil, fmt.Errorf("invalid rule %q", rule)
		}
		if _, ok := result[event]; !ok {
			result[event] = map[string]struct{}{}
		}
		result[event][action] = struct{}{}
	}
	return result, nil
}

func (r RuleSet) Matches(event, action string) bool {
	actions, ok := r[event]
	if !ok {
		return false
	}
	if _, ok := actions[actionWildcard]; ok {
		return true
	}
	_, ok = actions[action]
	return ok
}
