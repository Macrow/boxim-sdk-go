package provider

import (
	"log"

	"github.com/macrow/boxim-sdk-go/client"
	"github.com/macrow/boxim-sdk-go/collaboration"
	"github.com/macrow/boxim-sdk-go/config"
	"github.com/macrow/boxim-sdk-go/model"
	"github.com/macrow/boxim-sdk-go/tools"
)

type Provider struct {
	Client        *client.Client
	Config        *config.Config
	Tools         *tools.Tools
	Collaboration *collaboration.BotCollaborator

	connected bool
}

func NewProvider(cfg *config.Config) *Provider {
	c := client.NewClient(cfg)
	// c.Client is the embedded *api.Client
	t := tools.NewTools(c.Client)
	collab := collaboration.NewBotCollaborator(c.Client)

	return &Provider{
		Client:        c,
		Config:        cfg,
		Tools:         t,
		Collaboration: collab,
	}
}

func (p *Provider) Connect() error {
	if p.connected {
		log.Println("Provider already connected")
		return nil
	}
	if err := p.Client.Start(); err != nil {
		return err
	}
	p.connected = true
	return nil
}

func (p *Provider) Disconnect() {
	if !p.connected {
		return
	}
	p.Client.Stop()
	p.connected = false
}

// Start alias for Connect
func (p *Provider) Start() error {
	return p.Connect()
}

// Stop alias for Disconnect
func (p *Provider) Stop() {
	p.Disconnect()
}

// Delegate methods for convenience

func (p *Provider) SendPrivateMessage(recvID int64, content string) error {
	return p.Client.SendPrivateMessage(recvID, content, int(model.MessageTypeText))
}

func (p *Provider) SendGroupMessage(groupID int64, content string) error {
	return p.Client.SendGroupMessage(groupID, content, int(model.MessageTypeText), nil)
}

func (p *Provider) SendMessage(content string, groupID int64, recvID int64) error {
	if groupID > 0 {
		return p.SendGroupMessage(groupID, content)
	} else if recvID > 0 {
		return p.SendPrivateMessage(recvID, content)
	}
	return nil
}

func (p *Provider) OnMessage(handler client.EventHandler) {
	p.Client.OnMessage(handler)
}

func (p *Provider) OnConnect(handler client.ConnectHandler) {
	p.Client.OnConnect(handler)
}

func (p *Provider) OnDisconnect(handler client.ConnectHandler) {
	p.Client.OnDisconnect(handler)
}

// GetStatus returns the current status of the provider
func (p *Provider) GetStatus() map[string]interface{} {
	return map[string]interface{}{
		"connected":           p.connected,
		"websocket_connected": p.Client.IsConnected(),
		"has_token":           p.Client.AccessToken != "",
		"active_sessions":     len(p.Collaboration.GetActiveSessions()),
	}
}

func (p *Provider) CreateGroup(name, notice string, inviteIDs []int64) (*model.Group, error) {
	return p.Tools.CreateGroup(name, notice, inviteIDs, 0)
}

func (p *Provider) Collaborate(problem string, currentBotID int64, customerID int64, customerName, originalMessage, channel, chatID string) (*collaboration.CollaborationResult, error) {
	return p.Collaboration.StartCollaboration(problem, currentBotID, customerID, customerName, originalMessage, channel, chatID, nil)
}
