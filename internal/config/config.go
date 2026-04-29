package config

import (
	"fmt"
	"os"
	"strings"
)

type Config struct {
	BaseURL         string
	Email           string
	APIToken        string
	ExcludeStatuses []string
}

func Load() (*Config, error) {
	cfg := &Config{
		BaseURL:  os.Getenv("JIRA_BASE_URL"),
		Email:    os.Getenv("JIRA_EMAIL"),
		APIToken: os.Getenv("JIRA_API_TOKEN"),
	}
	if raw := os.Getenv("JIRA_EXCLUDE_STATUSES"); raw != "" {
		for _, s := range strings.Split(raw, ",") {
			if t := strings.TrimSpace(s); t != "" {
				cfg.ExcludeStatuses = append(cfg.ExcludeStatuses, t)
			}
		}
	}
	if cfg.BaseURL == "" {
		return nil, fmt.Errorf("JIRA_BASE_URL is required")
	}
	if cfg.Email == "" {
		return nil, fmt.Errorf("JIRA_EMAIL is required")
	}
	if cfg.APIToken == "" {
		return nil, fmt.Errorf("JIRA_API_TOKEN is required")
	}
	return cfg, nil
}
