package config

import (
	"time"
)

// CollaborationConfig 协作系统配置
type CollaborationConfig struct {
	WaitTimeout int `json:"wait_timeout" yaml:"wait_timeout"`
	MaxBots     int `json:"max_bots" yaml:"max_bots"`
}

// Config BoxIM SDK 配置
type Config struct {
	PlatformURL          string
	WSURL                string
	Username             string
	Password             string
	Timeout              time.Duration
	MaxRetries           int
	ReconnectInterval    time.Duration
	MaxReconnectAttempts int
	Debug                bool
	Collaboration        CollaborationConfig
}

// NewDefaultConfig 创建默认配置
func NewDefaultConfig() *Config {
	return &Config{
		PlatformURL:          "http://localhost:8080",
		Timeout:              30 * time.Second,
		MaxRetries:           3,
		ReconnectInterval:    5 * time.Second,
		MaxReconnectAttempts: 5,
		Debug:                false,
		Collaboration: CollaborationConfig{
			WaitTimeout: 120,
			MaxBots:     3,
		},
	}
}
