package config

import (
	"time"
)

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
	}
}
