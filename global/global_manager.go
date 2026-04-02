package global

import (
	"sync"

	"github.com/macrow/boxim-sdk-go/api"
	"github.com/macrow/boxim-sdk-go/client"
	"github.com/macrow/boxim-sdk-go/config"
	"github.com/macrow/boxim-sdk-go/provider"
)

var (
	manager     *GlobalBoxIMManager
	managerOnce sync.Once
)

type GlobalBoxIMManager struct {
	apiClient *api.Client
	provider  *provider.Provider
	config    *config.Config
	mu        sync.Mutex
}

func GetGlobalManager() *GlobalBoxIMManager {
	managerOnce.Do(func() {
		manager = &GlobalBoxIMManager{}
	})
	return manager
}

func (m *GlobalBoxIMManager) Initialize(platformURL, username, password string, cfg *config.Config) *api.Client {
	m.mu.Lock()
	defer m.mu.Unlock()

	if m.apiClient != nil && m.apiClient.AccessToken != "" {
		return m.apiClient
	}

	if cfg == nil {
		cfg = config.NewDefaultConfig()
	}
	cfg.PlatformURL = platformURL
	cfg.Username = username
	cfg.Password = password

	m.config = cfg
	m.apiClient = api.NewClient(cfg)
	_ = m.apiClient.Login()

	return m.apiClient
}

func (m *GlobalBoxIMManager) GetAPI() *api.Client {
	m.mu.Lock()
	defer m.mu.Unlock()
	return m.apiClient
}

func (m *GlobalBoxIMManager) GetProvider() *provider.Provider {
	m.mu.Lock()
	defer m.mu.Unlock()

	if m.apiClient == nil || m.apiClient.AccessToken == "" {
		return nil
	}

	if m.provider == nil {
		m.provider = provider.NewProvider(m.config)
		m.provider.Client = client.NewClient(m.config)
		m.provider.Client.AccessToken = m.apiClient.AccessToken
		m.provider.Client.RefreshToken = m.apiClient.RefreshToken
		m.provider.Client.UserID = m.apiClient.UserID
	}
	return m.provider
}
