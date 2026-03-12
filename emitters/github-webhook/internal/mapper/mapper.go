package mapper

import (
	"errors"
	"fmt"
	"time"
)

// Event is a single Chronicler event ready for ingest.
type Event map[string]any

// Result holds mapped events for a single GitHub webhook delivery.
type Result struct {
	Events []Event
}

// Map translates a parsed GitHub webhook payload into one or more Chronicler
// events conforming to specs/event-taxonomy.md.
//
// githubEvent is the value of X-GitHub-Event.
// deliveryID is the value of X-GitHub-Delivery (used in metadata).
// receiveTime is the UTC time the emitter received the webhook (fallback occurred_at).
// payload is the decoded JSON body.
func Map(githubEvent, deliveryID string, receiveTime time.Time, payload map[string]any) (*Result, error) {
	switch githubEvent {
	case "branch_protection_rule":
		return mapBranchProtectionRule(deliveryID, receiveTime, payload)
	case "member":
		return mapMember(deliveryID, receiveTime, payload)
	case "repository":
		return mapRepository(deliveryID, receiveTime, payload)
	default:
		return nil, fmt.Errorf("no mapper for github event %q", githubEvent)
	}
}

// mapBranchProtectionRule handles the branch_protection_rule webhook event.
// GitHub actions: created, edited, deleted
// Canonical event types: github.branch_protection_rule.{created,updated,deleted}
func mapBranchProtectionRule(deliveryID string, receiveTime time.Time, payload map[string]any) (*Result, error) {
	action, _ := payload["action"].(string)
	canonicalAction, err := normalizeBPRAction(action)
	if err != nil {
		return nil, err
	}

	owner, repo := repoOwner(payload)

	rule, _ := payload["rule"].(map[string]any)
	ruleID := stringField(rule, "id")
	branchPattern := stringField(rule, "name")

	subjectID := fmt.Sprintf("%s/%s", owner, repo)
	if ruleID != "" {
		subjectID = fmt.Sprintf("%s/%s:%s", owner, repo, ruleID)
	} else if branchPattern != "" {
		subjectID = fmt.Sprintf("%s/%s:%s", owner, repo, branchPattern)
	}

	meta := map[string]any{
		"provider_action":    action,
		"repo":               repo,
		"owner":              owner,
		"github_delivery_id": deliveryID,
	}
	if ruleID != "" {
		meta["rule_id"] = ruleID
	}
	if branchPattern != "" {
		meta["branch_pattern"] = branchPattern
	}

	e := Event{
		"event_type":  fmt.Sprintf("github.branch_protection_rule.%s", canonicalAction),
		"actor":       actorFromSender(payload),
		"subject":     subject("github.branch_protection_rule", subjectID),
		"occurred_at": receiveTime.UTC().Format(time.RFC3339),
		"metadata":    meta,
	}
	return &Result{Events: []Event{e}}, nil
}

// normalizeBPRAction maps GitHub's branch_protection_rule action to the
// canonical action vocabulary defined in specs/event-taxonomy.md.
func normalizeBPRAction(action string) (string, error) {
	switch action {
	case "created":
		return "created", nil
	case "edited":
		return "updated", nil
	case "deleted":
		return "deleted", nil
	default:
		return "", fmt.Errorf("unsupported branch_protection_rule action %q", action)
	}
}

// mapMember handles the member webhook event.
// GitHub actions: added, removed
// Canonical event types: github.repo_member.{added,removed}
func mapMember(deliveryID string, receiveTime time.Time, payload map[string]any) (*Result, error) {
	action, _ := payload["action"].(string)
	if action != "added" && action != "removed" {
		return nil, fmt.Errorf("unsupported member action %q", action)
	}

	owner, repo := repoOwner(payload)
	member, _ := payload["member"].(map[string]any)
	memberLogin := stringField(member, "login")

	subjectID := fmt.Sprintf("%s/%s:%s", owner, repo, memberLogin)

	e := Event{
		"event_type": fmt.Sprintf("github.repo_member.%s", action),
		"actor":      actorFromSender(payload),
		"subject":    subject("github.repo_member", subjectID),
		"occurred_at": receiveTime.UTC().Format(time.RFC3339),
		"metadata": map[string]any{
			"provider_action":    action,
			"repo":               repo,
			"owner":              owner,
			"member_login":       memberLogin,
			"github_delivery_id": deliveryID,
		},
	}
	return &Result{Events: []Event{e}}, nil
}

// mapRepository handles the repository webhook event.
// GitHub actions: edited (others are ignored by the filter)
// Canonical event type: github.repository.updated
func mapRepository(deliveryID string, receiveTime time.Time, payload map[string]any) (*Result, error) {
	action, _ := payload["action"].(string)
	if action != "edited" {
		return nil, fmt.Errorf("unsupported repository action %q", action)
	}

	owner, repo := repoOwner(payload)
	repository, _ := payload["repository"].(map[string]any)
	repositoryID := stringField(repository, "id")

	subjectID := fmt.Sprintf("%s/%s", owner, repo)

	meta := map[string]any{
		"provider_action":    action,
		"repo":               repo,
		"owner":              owner,
		"github_delivery_id": deliveryID,
	}
	if repositoryID != "" {
		meta["repository_id"] = repositoryID
	}

	e := Event{
		"event_type":  "github.repository.updated",
		"actor":       actorFromSender(payload),
		"subject":     subject("github.repository", subjectID),
		"occurred_at": receiveTime.UTC().Format(time.RFC3339),
		"metadata":    meta,
	}
	return &Result{Events: []Event{e}}, nil
}

// actorFromSender builds the actor map from the payload's sender field.
// sender.type == "Bot" → github.app, otherwise → github.user.
// Falls back to system/unknown if sender is absent.
func actorFromSender(payload map[string]any) map[string]any {
	sender, ok := payload["sender"].(map[string]any)
	if !ok {
		return map[string]any{"type": "system", "id": "unknown"}
	}
	login := stringField(sender, "login")
	senderType := stringField(sender, "type")
	if senderType == "Bot" {
		slug := stringField(sender, "slug")
		if slug == "" {
			slug = login
		}
		return map[string]any{"type": "github.app", "id": slug}
	}
	if login != "" {
		return map[string]any{"type": "github.user", "id": login}
	}
	return map[string]any{"type": "system", "id": "unknown"}
}

func subject(typ, id string) map[string]any {
	return map[string]any{"type": typ, "id": id}
}

// repoOwner extracts the repository owner and name from a webhook payload.
// The repository field is the standard location across all webhook types.
func repoOwner(payload map[string]any) (owner, repo string) {
	repository, _ := payload["repository"].(map[string]any)
	repo = stringField(repository, "name")
	org, _ := repository["owner"].(map[string]any)
	owner = stringField(org, "login")
	return owner, repo
}

// stringField safely retrieves a string value from a map.
func stringField(m map[string]any, key string) string {
	if m == nil {
		return ""
	}
	v, _ := m[key].(string)
	return v
}

// ErrNoMapper is returned when no mapper exists for the given GitHub event type.
var ErrNoMapper = errors.New("no mapper for github event type")
