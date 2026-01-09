package main

import (
	"errors"
	"fmt"
	"os"
	"strconv"
)

const (
	defaultListenAddr = ":8080"
	defaultMaxBody    = int64(1024 * 1024)
)

type Config struct {
	ListenAddr    string
	ChroniclerURL string
	TenantID      string
	WebhookSecret string
	Rules         RuleSet
	MaxBodyBytes  int64
}

func LoadConfig() (Config, error) {
	cfg := Config{
		ListenAddr:   getenvOrDefault("LISTEN_ADDR", defaultListenAddr),
		MaxBodyBytes: defaultMaxBody,
	}

	cfg.ChroniclerURL = os.Getenv("CHRONICLER_URL")
	cfg.TenantID = os.Getenv("CHRONICLER_TENANT_ID")
	cfg.WebhookSecret = os.Getenv("GITHUB_WEBHOOK_SECRET")

	if cfg.ChroniclerURL == "" || cfg.TenantID == "" || cfg.WebhookSecret == "" {
		return Config{}, errors.New("CHRONICLER_URL, CHRONICLER_TENANT_ID, and GITHUB_WEBHOOK_SECRET are required")
	}

	if raw := os.Getenv("FORWARD_RULES"); raw != "" {
		rules, err := ParseRuleSet(raw)
		if err != nil {
			return Config{}, fmt.Errorf("parse FORWARD_RULES: %w", err)
		}
		cfg.Rules = rules
	} else {
		cfg.Rules = DefaultRuleSet()
	}

	if raw := os.Getenv("MAX_BODY_BYTES"); raw != "" {
		value, err := strconv.ParseInt(raw, 10, 64)
		if err != nil {
			return Config{}, fmt.Errorf("parse MAX_BODY_BYTES: %w", err)
		}
		cfg.MaxBodyBytes = value
	}

	return cfg, nil
}

func getenvOrDefault(key, fallback string) string {
	value := os.Getenv(key)
	if value == "" {
		return fallback
	}
	return value
}
