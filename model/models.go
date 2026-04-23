package model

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
