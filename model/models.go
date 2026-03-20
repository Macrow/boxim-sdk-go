package model

import "time"

// MessageType 消息类型
type MessageType int

const (
	MessageTypeText  MessageType = 0
	MessageTypeImage MessageType = 1
	MessageTypeFile  MessageType = 2
	MessageTypeAudio MessageType = 3
	MessageTypeVideo MessageType = 4

	// System message types
	MessageTypeRecall  MessageType = 10
	MessageTypeReaded  MessageType = 11
	MessageTypeReceipt MessageType = 12
	MessageTypeTipTime MessageType = 20
	MessageTypeTipText MessageType = 21
)

func (t MessageType) IsSystemMessage() bool {
	switch t {
	case MessageTypeRecall, MessageTypeReaded, MessageTypeReceipt, MessageTypeTipTime, MessageTypeTipText:
		return true
	default:
		return false
	}
}

// BotProfile Bot档案
type BotProfile struct {
	UserID       int64    `json:"userId"`
	Username     string   `json:"username"`
	Nickname     string   `json:"nickname"`
	Introduction string   `json:"introduction"`
	Avatar       string   `json:"avatar"`
	Capabilities []string `json:"capabilities,omitempty"`
}

// Message 消息模型
type Message struct {
	ID         int64  `json:"id,omitempty"`
	SenderID   int64  `json:"senderId"`
	SenderName string `json:"senderName"`

	// WebSocket fields compatibility
	SendID       int64  `json:"sendId,omitempty"`
	SendNickName string `json:"sendNickName,omitempty"`
	SendTime     int64  `json:"sendTime,omitempty"`
	CreateTime   int64  `json:"createTime,omitempty"`

	Content   string      `json:"content"`
	Type      MessageType `json:"type"`
	GroupID   int64       `json:"groupId,omitempty"`
	RecvID    int64       `json:"recvId,omitempty"`
	Timestamp int64       `json:"timestamp"`
	AtUserIDs []int64     `json:"atUserIds,omitempty"`
	Cmd       int         `json:"cmd,omitempty"` // WebSocket cmd: 3=private, 4=group
}

// Group 群组模型
type Group struct {
	ID          int64  `json:"id"`
	Name        string `json:"name"`
	Notice      string `json:"notice"`
	OwnerID     int64  `json:"ownerId"`
	MemberCount int    `json:"memberCount"`
	CreatedAt   int64  `json:"createTime"`
}

// CollaborationSession 协作会话
type CollaborationSession struct {
	SessionID       string                   `json:"sessionId"`
	GroupID         string                   `json:"groupId"`
	Problem         string                   `json:"problem"`
	OriginalMessage string                   `json:"originalMessage"`
	CustomerID      string                   `json:"customerId"`
	CustomerName    string                   `json:"customerName"`
	MatchedBots     []BotProfile             `json:"matchedBots"`
	Status          string                   `json:"status"`
	Results         []map[string]interface{} `json:"results"`
	Channel         string                   `json:"channel,omitempty"`
	ChatID          string                   `json:"chatId,omitempty"`
	CreatedAt       int64                    `json:"createdAt"`
	UpdatedAt       int64                    `json:"updatedAt"`
}

// ConnectionConfig 连接配置 (Internal use mostly)
type ConnectionConfig struct {
	PlatformURL          string
	Username             string
	Password             string
	Timeout              time.Duration
	MaxRetries           int
	ReconnectInterval    time.Duration
	MaxReconnectAttempts int
}
