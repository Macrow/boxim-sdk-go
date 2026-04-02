package collaboration

import (
	"fmt"
	"log"
	"regexp"
	"strings"
	"sync"
	"time"

	"github.com/macrow/boxim-sdk-go/api"
	"github.com/macrow/boxim-sdk-go/model"
	"github.com/macrow/boxim-sdk-go/tools"
)

type CollaborationResult struct {
	Success     bool
	SessionID   string
	GroupID     int64
	Message     string
	MatchedBots []model.BotProfile
}

type CollaborationSession struct {
	SessionID       string
	GroupID         string
	Problem         string
	OriginalMessage string
	CustomerID      string
	CustomerName    string
	MatchedBots     []model.BotProfile
	Status          string
	Results         []map[string]interface{}
	Channel         string
	ChatID          string
	CreatedAt       int64
	UpdatedAt       int64
}

type MessageFilter func(*model.Message) bool

type BotCollaborator struct {
	api            *api.Client
	tools          *tools.Tools
	sessions       map[string]*CollaborationSession
	mu             sync.Mutex
	messageFilters []MessageFilter
}

func NewBotCollaborator(api *api.Client) *BotCollaborator {
	return &BotCollaborator{
		api:      api,
		tools:    tools.NewTools(api),
		sessions: make(map[string]*CollaborationSession),
	}
}

func (c *BotCollaborator) StartCollaboration(
	problem string,
	currentBotID int64,
	customerID int64,
	customerName string,
	originalMessage string,
	channel string,
	chatID string,
	extraInviteIDs []int64,
) (*CollaborationResult, error) {
	log.Printf("Starting collaboration: %s...", runicSubstr(problem, 50))

	// 1. Get bots and match
	matchedBots, err := c.tools.MatchBotsByProblem(problem, nil, 3)
	if err != nil {
		return &CollaborationResult{Success: false, Message: fmt.Sprintf("Error matching bots: %v", err)}, nil
	}
	if len(matchedBots) == 0 {
		return &CollaborationResult{Success: false, Message: "No suitable bots found"}, nil
	}

	log.Printf("Matched %d bots", len(matchedBots))

	// 2. Create group
	group, err := c.tools.CreateCollaborationGroup(problem, matchedBots, currentBotID, extraInviteIDs)
	if err != nil {
		return &CollaborationResult{Success: false, Message: fmt.Sprintf("Failed to create group: %v", err)}, nil
	}

	// 3. Send collaboration message
	if err := c.tools.SendCollaborationMessage(group.ID, problem, originalMessage, matchedBots, ""); err != nil {
		log.Printf("Failed to send collaboration message: %v", err)
		// We continue anyway as group is created
	}

	// 4. Create session
	sessionID := fmt.Sprintf("collab_%d_%d", group.ID, time.Now().Unix())
	session := &CollaborationSession{
		SessionID:       sessionID,
		GroupID:         fmt.Sprintf("%d", group.ID),
		Problem:         problem,
		OriginalMessage: originalMessage,
		CustomerID:      fmt.Sprintf("%d", customerID),
		CustomerName:    customerName,
		MatchedBots:     matchedBots,
		Status:          "processing",
		Channel:         channel,
		ChatID:          chatID,
		CreatedAt:       time.Now().Unix(),
		UpdatedAt:       time.Now().Unix(),
	}

	c.mu.Lock()
	c.sessions[sessionID] = session
	c.mu.Unlock()

	log.Printf("Collaboration session created: %s", sessionID)

	var botNames []string
	for _, bot := range matchedBots {
		botNames = append(botNames, bot.Nickname)
	}

	msg := fmt.Sprintf("已为您创建专业协作群，邀请专家: %s\n群名称: %s\n正在处理中，请稍候...",
		strings.Join(botNames, ", "), group.Name)

	return &CollaborationResult{
		Success:     true,
		SessionID:   sessionID,
		GroupID:     group.ID,
		Message:     msg,
		MatchedBots: matchedBots,
	}, nil
}

func (c *BotCollaborator) MonitorAndSummarize(
	groupID int64,
	sessionID string,
	customerID int64,
	customerName string,
	checkInterval time.Duration,
	maxChecks int,
	completionKeywords []string,
) string {
	c.mu.Lock()
	session, exists := c.sessions[sessionID]
	c.mu.Unlock()

	if !exists {
		return "Error: Session not found"
	}

	if len(completionKeywords) == 0 {
		completionKeywords = []string{"完成", "done", "finished"}
	}

	log.Printf("Starting monitoring for group %d", groupID)

	botReplies := make([]map[string]interface{}, 0)
	checkedCount := 0

	for checkedCount < maxChecks {
		msgs, err := c.api.GetGroupMessages(groupID, 1, 50)
		if err == nil {
			newReplies := c.filterBotReplies(msgs, session.MatchedBots, botReplies)
			botReplies = append(botReplies, newReplies...)

			if c.checkCompletion(botReplies, completionKeywords) {
				log.Printf("Completion detected, summarizing...")
				return c.summarizeAndReply(session, customerID, customerName, botReplies)
			}
		}

		checkedCount++
		time.Sleep(checkInterval)
	}

	log.Printf("Monitoring timeout, using existing replies")
	if len(botReplies) > 0 {
		return c.summarizeAndReply(session, customerID, customerName, botReplies)
	}

	return "Monitoring timeout: No bot replies detected"
}

func (c *BotCollaborator) filterBotReplies(
	messages []model.Message,
	matchedBots []model.BotProfile,
	existingReplies []map[string]interface{},
) []map[string]interface{} {
	matchedBotIDs := make(map[int64]bool)
	for _, bot := range matchedBots {
		matchedBotIDs[bot.UserID] = true
	}

	existingIDs := make(map[int64]bool)
	for _, reply := range existingReplies {
		if id, ok := reply["id"].(int64); ok {
			existingIDs[id] = true
		}
	}

	var newReplies []map[string]interface{}

	for _, msg := range messages {
		if !matchedBotIDs[msg.SenderID] {
			continue
		}
		if existingIDs[msg.ID] {
			continue
		}

		content := strings.TrimSpace(msg.Content)
		if content == "" {
			continue
		}
		if strings.Contains(content, "协作任务") {
			continue
		}
		if strings.Contains(content, "邀请") && strings.Contains(content, "加入了群聊") {
			continue
		}

		skip := false
		for _, filter := range c.messageFilters {
			if !filter(&msg) {
				skip = true
				break
			}
		}
		if skip {
			continue
		}

		newReplies = append(newReplies, map[string]interface{}{
			"id":          msg.ID,
			"sender_id":   msg.SenderID,
			"sender_name": msg.SenderName,
			"content":     content,
			"timestamp":   msg.Timestamp,
		})
	}

	return newReplies
}

func (c *BotCollaborator) checkCompletion(replies []map[string]interface{}, keywords []string) bool {
	for _, reply := range replies {
		content, _ := reply["content"].(string)
		for _, kw := range keywords {
			if strings.Contains(content, kw) {
				return true
			}
		}
	}
	return false
}

func (c *BotCollaborator) summarizeAndReply(
	session *CollaborationSession,
	customerID int64,
	customerName string,
	messages []map[string]interface{},
) string {
	validReplies := c.extractValidReplies(messages)
	if len(validReplies) == 0 {
		return "No valid replies detected"
	}

	status := c.analyzeStatus(validReplies)
	notes := c.extractNotes(validReplies)
	title := c.tools.DetermineTitle(session.Problem)
	orderNumber := c.tools.ExtractOrderNumber(session.OriginalMessage)

	err := c.tools.SendSummaryMessage(customerID, title, status, notes, orderNumber)
	if err != nil {
		log.Printf("Failed to send summary: %v", err)
		return fmt.Sprintf("Error sending summary: %v", err)
	}

	c.mu.Lock()
	session.Status = "completed"
	session.Results = messages
	session.UpdatedAt = time.Now().Unix()
	c.mu.Unlock()

	return "✅ Successfully summarized and replied to customer"
}

func (c *BotCollaborator) extractValidReplies(messages []map[string]interface{}) []struct{ Sender, Content string } {
	seen := make(map[string]bool)
	var valid []struct{ Sender, Content string }

	for _, msg := range messages {
		content, _ := msg["content"].(string)
		sender, _ := msg["sender_name"].(string)
		if sender == "" {
			sender = "Unknown"
		}

		key := fmt.Sprintf("%s:%s", sender, content)
		if seen[key] {
			continue
		}
		seen[key] = true

		if content == "" {
			continue
		}
		if !strings.Contains(content, "@") && !strings.Contains(content, "完成") {
			continue
		}
		if strings.Contains(content, "协作任务") {
			continue
		}

		valid = append(valid, struct{ Sender, Content string }{Sender: sender, Content: content})
	}
	return valid
}

func (c *BotCollaborator) analyzeStatus(replies []struct{ Sender, Content string }) string {
	for _, r := range replies {
		if strings.Contains(r.Content, "完成") {
			return "已处理完成"
		}
		if strings.Contains(r.Content, "物流") || strings.Contains(r.Content, "快递") {
			return "物流查询中"
		}
	}
	return "处理中"
}

// ==================== Session Management ====================

func (c *BotCollaborator) GetSession(sessionID string) (*CollaborationSession, bool) {
	c.mu.Lock()
	defer c.mu.Unlock()
	sess, ok := c.sessions[sessionID]
	return sess, ok
}

func (c *BotCollaborator) GetActiveSessions() []*CollaborationSession {
	c.mu.Lock()
	defer c.mu.Unlock()
	var active []*CollaborationSession
	for _, sess := range c.sessions {
		if sess.Status == "processing" {
			active = append(active, sess)
		}
	}
	return active
}

func (c *BotCollaborator) CloseSession(sessionID string) bool {
	c.mu.Lock()
	defer c.mu.Unlock()
	if sess, ok := c.sessions[sessionID]; ok {
		sess.Status = "closed"
		return true
	}
	return false
}

func (c *BotCollaborator) extractNotes(replies []struct{ Sender, Content string }) []string {
	var notes []string
	reAt := regexp.MustCompile(`@[\w\p{Han}]+`)

	for _, r := range replies {
		note := reAt.ReplaceAllString(r.Content, "")
		note = strings.TrimSpace(note)

		if strings.Contains(note, "完成") {
			note = strings.ReplaceAll(note, "完成", "")
			note = strings.TrimSpace(note)
			if strings.HasPrefix(note, "，") {
				note = strings.TrimSpace(note[3:]) // UTF-8 comma is 3 bytes? No, wait.
				// Just trim prefix
				note = strings.TrimPrefix(note, "，")
			}
		}
		note = strings.TrimSpace(note)

		if note != "" {
			notes = append(notes, fmt.Sprintf("%s: %s", r.Sender, note))
		}
	}
	return notes
}

func runicSubstr(s string, length int) string {
	runes := []rune(s)
	if len(runes) > length {
		return string(runes[:length])
	}
	return s
}
