package main

import (
	"fmt"
	"strings"
	"time"
)

func MapEvent(eventName string, payload webhookPayload, deliveryID string, receivedAt time.Time) ([]ChroniclerEvent, bool) {
	action := payload.Action
	if action == "" {
		action = actionNone
	}

	actor := buildActor(payload)
	repoFullName := payload.Repository.FullName
	owner := payload.Organization.Login
	if owner == "" {
		owner = payload.Repository.Owner.Login
	}

	metadata := map[string]interface{}{
		"github_delivery_id": deliveryID,
		"github_event":       eventName,
		"action":             action,
		"repo":               repoFullName,
		"owner":              owner,
	}

	var occurredAt time.Time
	var ok bool

	switch eventName {
	case "branch_protection_rule":
		if action != "created" && action != "edited" && action != "deleted" {
			return nil, false
		}
		occurredAt, ok = parseTimestamp(payload.BranchProtectionRule.UpdatedAt)
		if !ok {
			occurredAt, ok = parseTimestamp(payload.BranchProtectionRule.CreatedAt)
		}
		if !ok {
			occurredAt = receivedAt
		}
		ruleID := payload.BranchProtectionRule.ID
		ruleName := payload.BranchProtectionRule.Name
		identifier := ruleName
		if ruleID != 0 {
			identifier = fmt.Sprintf("%d", ruleID)
		}
		if identifier == "" {
			identifier = "unknown"
		}
		subject := Subject{
			Type: "github.branch_protection_rule",
			ID:   fmt.Sprintf("%s:%s", repoFullName, identifier),
		}
		metadata["branch_protection_rule_id"] = ruleID
		return []ChroniclerEvent{buildEvent(eventName, action, occurredAt, actor, subject, metadata)}, true
	case "member":
		if action != "added" && action != "removed" {
			return nil, false
		}
		occurredAt = receivedAt
		memberLogin := payload.Member.Login
		if memberLogin == "" {
			memberLogin = "unknown"
		}
		subject := Subject{
			Type: "github.repo_member",
			ID:   fmt.Sprintf("%s:%s", repoFullName, memberLogin),
		}
		metadata["member_id"] = payload.Member.ID
		return []ChroniclerEvent{buildEvent(eventName, action, occurredAt, actor, subject, metadata)}, true
	case "repository":
		if action != "edited" {
			return nil, false
		}
		occurredAt, ok = parseTimestamp(payload.Repository.UpdatedAt)
		if !ok {
			occurredAt = receivedAt
		}
		subject := Subject{
			Type: "github.repo",
			ID:   repoFullName,
		}
		metadata["repository_id"] = payload.Repository.ID
		return []ChroniclerEvent{buildEvent(eventName, action, occurredAt, actor, subject, metadata)}, true
	default:
		return nil, false
	}
}

func buildActor(payload webhookPayload) Actor {
	actorType := "github.user"
	if isGithubApp(payload.Sender.Type) {
		actorType = "github.app"
	}
	actorID := payload.Sender.Login
	if actorID == "" {
		actorID = "unknown"
	}
	return Actor{Type: actorType, ID: actorID}
}

func isGithubApp(senderType string) bool {
	switch strings.ToLower(senderType) {
	case "bot", "app", "integration":
		return true
	default:
		return false
	}
}

func buildEvent(eventName, action string, occurredAt time.Time, actor Actor, subject Subject, metadata map[string]interface{}) ChroniclerEvent {
	payload := map[string]interface{}{}
	for key, value := range metadata {
		payload[key] = value
	}
	return ChroniclerEvent{
		EventType:  fmt.Sprintf("github.%s.%s", eventName, action),
		OccurredAt: occurredAt.UTC().Format(time.RFC3339Nano),
		Actor:      actor,
		Subject:    subject,
		Metadata:   payload,
	}
}
