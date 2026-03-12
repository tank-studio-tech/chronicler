package config

import (
	"errors"
	"os"
	"strconv"
)

const (
	defaultPort         = "8080"
	defaultMaxBodyBytes = 5 * 1024 * 1024 // 5MB
	defaultForwardRules = "branch_protection_rule:created,branch_protection_rule:edited,branch_protection_rule:deleted,member:added,member:removed,repository:edited"
)

type Config struct {
	GithubWebhookSecret string
	ChroniclerURL       string
	ChroniclerTenantID  string
	ForwardRules        string
	MaxBodyBytes        int64
	Port                string
}

func Load() (*Config, error) {
	c := &Config{
		GithubWebhookSecret: os.Getenv("GITHUB_WEBHOOK_SECRET"),
		ChroniclerURL:       os.Getenv("CHRONICLER_URL"),
		ChroniclerTenantID:  os.Getenv("CHRONICLER_TENANT_ID"),
		ForwardRules:        os.Getenv("FORWARD_RULES"),
		Port:                os.Getenv("PORT"),
	}

	if c.GithubWebhookSecret == "" {
		return nil, errors.New("GITHUB_WEBHOOK_SECRET is required")
	}
	if c.ChroniclerURL == "" {
		return nil, errors.New("CHRONICLER_URL is required")
	}

	if c.ForwardRules == "" {
		c.ForwardRules = defaultForwardRules
	}
	if c.Port == "" {
		c.Port = defaultPort
	}

	maxBody := os.Getenv("MAX_BODY_BYTES")
	if maxBody != "" {
		n, err := strconv.ParseInt(maxBody, 10, 64)
		if err != nil {
			return nil, errors.New("MAX_BODY_BYTES must be an integer")
		}
		c.MaxBodyBytes = n
	} else {
		c.MaxBodyBytes = defaultMaxBodyBytes
	}

	return c, nil
}
