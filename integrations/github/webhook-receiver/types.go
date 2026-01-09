package main

import "time"

type webhookPayload struct {
	Action               string               `json:"action"`
	Sender               sender               `json:"sender"`
	Repository           repo                 `json:"repository"`
	Organization         org                  `json:"organization"`
	BranchProtectionRule branchProtectionRule `json:"branch_protection_rule"`
	Member               member               `json:"member"`
}

type sender struct {
	Login string `json:"login"`
	Type  string `json:"type"`
}

type repo struct {
	ID        int64  `json:"id"`
	FullName  string `json:"full_name"`
	UpdatedAt string `json:"updated_at"`
	Owner     owner  `json:"owner"`
}

type owner struct {
	Login string `json:"login"`
}

type org struct {
	Login string `json:"login"`
}

type branchProtectionRule struct {
	ID        int64  `json:"id"`
	Name      string `json:"name"`
	CreatedAt string `json:"created_at"`
	UpdatedAt string `json:"updated_at"`
}

type member struct {
	ID    int64  `json:"id"`
	Login string `json:"login"`
}

type ChroniclerBatch struct {
	Events []ChroniclerEvent `json:"events"`
}

type ChroniclerEvent struct {
	EventType  string                 `json:"event_type"`
	OccurredAt string                 `json:"occurred_at"`
	Actor      Actor                  `json:"actor"`
	Subject    Subject                `json:"subject"`
	Metadata   map[string]interface{} `json:"metadata"`
}

type Actor struct {
	Type string `json:"type"`
	ID   string `json:"id"`
}

type Subject struct {
	Type string `json:"type"`
	ID   string `json:"id"`
}

func parseTimestamp(value string) (time.Time, bool) {
	if value == "" {
		return time.Time{}, false
	}
	parsed, err := time.Parse(time.RFC3339Nano, value)
	if err == nil {
		return parsed, true
	}
	parsed, err = time.Parse(time.RFC3339, value)
	if err == nil {
		return parsed, true
	}
	return time.Time{}, false
}
