package client

import (
	"context"
	"encoding/json"
	"fmt"
	"log"
	"strings"
	"sync"
	"time"

	"github.com/boxim/boxim-sdk-go/api"
	"github.com/boxim/boxim-sdk-go/config"
	"github.com/boxim/boxim-sdk-go/model"
	"github.com/gorilla/websocket"
)

type EventHandler func(*model.Message)
type ConnectHandler func()

type Client struct {
	*api.Client
	conn               *websocket.Conn
	mu                 sync.Mutex
	running            bool
	eventHandlers      []EventHandler
	groupHandlers      map[string][]EventHandler
	connectHandlers    []ConnectHandler
	disconnectHandlers []ConnectHandler
	done               chan struct{}
}

func NewClient(cfg *config.Config) *Client {
	return &Client{
		Client:        api.NewClient(cfg),
		groupHandlers: make(map[string][]EventHandler),
		done:          make(chan struct{}),
	}
}

func (c *Client) OnMessage(h EventHandler) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.eventHandlers = append(c.eventHandlers, h)
}

func (c *Client) OnGroupMessage(groupId string, h EventHandler) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.groupHandlers[groupId] = append(c.groupHandlers[groupId], h)
}

func (c *Client) RemoveGroupHandler(groupId string, h EventHandler) {
	c.ClearGroupHandlers(groupId)
}

func (c *Client) ClearGroupHandlers(groupId string) {
	c.mu.Lock()
	defer c.mu.Unlock()
	delete(c.groupHandlers, groupId)
}

func (c *Client) OnConnect(h ConnectHandler) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.connectHandlers = append(c.connectHandlers, h)
}

func (c *Client) OnDisconnect(h ConnectHandler) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.disconnectHandlers = append(c.disconnectHandlers, h)
}

func (c *Client) IsConnected() bool {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.conn != nil
}

func (c *Client) Start() error {
	c.mu.Lock()
	if c.running {
		c.mu.Unlock()
		return nil
	}
	c.running = true
	c.mu.Unlock()

	// Login first to get token
	if c.AccessToken == "" {
		if err := c.Login(); err != nil {
			// If login fails, we return error and don't start loop
			c.mu.Lock()
			c.running = false
			c.mu.Unlock()
			return err
		}
	}

	go c.runLoop()
	return nil
}

func (c *Client) Stop() {
	c.mu.Lock()
	defer c.mu.Unlock()
	if !c.running {
		return
	}
	c.running = false
	close(c.done)
	if c.conn != nil {
		c.conn.Close()
	}
}

func (c *Client) runLoop() {
	reconnectAttempts := 0
	for {
		c.mu.Lock()
		if !c.running {
			c.mu.Unlock()
			return
		}
		c.mu.Unlock()

		if err := c.connect(); err != nil {
			log.Printf("Connection failed: %v", err)
			reconnectAttempts++
			if reconnectAttempts > c.Config.MaxReconnectAttempts {
				log.Printf("Max reconnect attempts reached, stopping client")
				c.Stop()
				return
			}

			// Exponential backoff
			backoff := time.Duration(1<<reconnectAttempts) * time.Second
			if backoff > 30*time.Second {
				backoff = 30 * time.Second
			}

			select {
			case <-time.After(backoff):
				continue
			case <-c.done:
				return
			}
		}

		// Reset reconnect count on successful connection
		reconnectAttempts = 0
		c.notifyConnect()

		// Context for this connection session
		ctx, cancel := context.WithCancel(context.Background())

		// Start Heartbeat
		go c.heartbeatLoop(ctx)

		// Block on read loop (it returns when error occurs)
		err := c.readLoop()

		// If readLoop returns, connection is broken
		if err != nil {
			log.Printf("Connection lost: %v", err)
		}

		// Cancel heartbeat
		cancel()

		c.notifyDisconnect()
		// Loop back to reconnect
	}
}

func (c *Client) connect() error {
	wsURL := strings.Replace(c.Config.PlatformURL, "http", "ws", 1) + "/im"
	// Ensure ws/wss matches http/https
	if strings.HasPrefix(c.Config.PlatformURL, "https") {
		wsURL = strings.Replace(c.Config.PlatformURL, "https", "wss", 1) + "/im"
	}

	conn, _, err := websocket.DefaultDialer.Dial(wsURL, nil)
	if err != nil {
		return err
	}

	// Set initial read deadline (90s = 3x heartbeat interval)
	conn.SetReadDeadline(time.Now().Add(90 * time.Second))

	// Register Pong handler to reset read deadline on server response
	conn.SetPongHandler(func(string) error {
		conn.SetReadDeadline(time.Now().Add(90 * time.Second))
		return nil
	})

	// Send login message immediately
	loginMsg := map[string]interface{}{
		"cmd": 0,
		"data": map[string]string{
			"accessToken": c.AccessToken,
		},
	}
	if err := conn.WriteJSON(loginMsg); err != nil {
		conn.Close()
		return err
	}

	c.mu.Lock()
	c.conn = conn
	c.mu.Unlock()
	return nil
}

func (c *Client) readLoop() error {
	defer c.conn.Close()
	for {
		_, message, err := c.conn.ReadMessage()
		if err != nil {
			return err
		}
		c.handleMessage(message)
	}
}

func (c *Client) heartbeatLoop(ctx context.Context) {
	ticker := time.NewTicker(30 * time.Second)
	defer ticker.Stop()

	for {
		select {
		case <-c.done:
			return
		case <-ctx.Done():
			return
		case <-ticker.C:
			c.mu.Lock()
			if c.conn == nil {
				c.mu.Unlock()
				return
			}
			c.conn.SetWriteDeadline(time.Now().Add(10 * time.Second))
			heartbeatMsg := map[string]interface{}{
				"cmd":  1,
				"data": map[string]interface{}{},
			}
			err := c.conn.WriteJSON(heartbeatMsg)
			c.mu.Unlock()

			if err != nil {
				log.Printf("Heartbeat failed: %v", err)
				return
			}
		}
	}
}

func (c *Client) handleMessage(raw []byte) {
	var base struct {
		Cmd     int             `json:"cmd"`
		MsgType int             `json:"msgType"`
		Data    json.RawMessage `json:"data"`
	}
	if err := json.Unmarshal(raw, &base); err != nil {
		// Just log, don't break connection
		return
	}

	if base.Cmd == 3 || base.Cmd == 4 { // Private or Group
		var msg model.Message
		if err := json.Unmarshal(base.Data, &msg); err != nil {
			return
		}
		msg.Cmd = base.Cmd // retain source cmd

		// WebSocket compatibility: map sendId -> senderId, sendNickName -> senderName
		if msg.SenderID == 0 && msg.SendID != 0 {
			msg.SenderID = msg.SendID
		}
		if msg.SenderName == "" && msg.SendNickName != "" {
			msg.SenderName = msg.SendNickName
		}
		if msg.Timestamp == 0 {
			if msg.SendTime != 0 {
				msg.Timestamp = msg.SendTime
			} else if msg.CreateTime != 0 {
				msg.Timestamp = msg.CreateTime
			} else {
				msg.Timestamp = time.Now().Unix()
			}
		}

		c.mu.Lock()

		var groupHandlers []EventHandler
		if msg.GroupID != 0 {
			groupIdStr := fmt.Sprintf("%d", msg.GroupID)
			if handlers, ok := c.groupHandlers[groupIdStr]; ok {
				groupHandlers = make([]EventHandler, len(handlers))
				copy(groupHandlers, handlers)
			}
		}

		handlers := make([]EventHandler, len(c.eventHandlers))
		copy(handlers, c.eventHandlers)
		c.mu.Unlock()

		for _, h := range groupHandlers {
			go h(&msg)
		}

		for _, h := range handlers {
			go h(&msg)
		}
	}
}

func (c *Client) notifyConnect() {
	c.mu.Lock()
	handlers := make([]ConnectHandler, len(c.connectHandlers))
	copy(handlers, c.connectHandlers)
	c.mu.Unlock()
	for _, h := range handlers {
		go h()
	}
}

func (c *Client) notifyDisconnect() {
	c.mu.Lock()
	handlers := make([]ConnectHandler, len(c.disconnectHandlers))
	copy(handlers, c.disconnectHandlers)
	c.mu.Unlock()
	for _, h := range handlers {
		go h()
	}
}
