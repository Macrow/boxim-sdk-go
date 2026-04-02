package tools

import (
	"fmt"
	"log"
	"regexp"
	"strings"

	"github.com/macrow/boxim-sdk-go/api"
	"github.com/macrow/boxim-sdk-go/model"
)

type Tools struct {
	api *api.Client
}

func NewTools(api *api.Client) *Tools {
	return &Tools{api: api}
}

// ==================== Group Tools ====================

func (t *Tools) CreateGroup(name, notice string, inviteIDs []int64, maxNameLength int) (*model.Group, error) {
	if maxNameLength > 0 && len(name) > maxNameLength {
		name = name[:maxNameLength-3] + "..."
	}

	group, err := t.api.CreateGroup(name, notice, inviteIDs)
	if err != nil {
		log.Printf("Failed to create group: %v", err)
		return nil, err
	}
	return group, nil
}

func (t *Tools) CreateCollaborationGroup(problem string, matchedBots []model.BotProfile, currentBotID int64, extraUserIDs []int64) (*model.Group, error) {
	var inviteIDs []int64
	seen := make(map[int64]bool)

	for _, bot := range matchedBots {
		if bot.UserID != currentBotID && !seen[bot.UserID] {
			inviteIDs = append(inviteIDs, bot.UserID)
			seen[bot.UserID] = true
		}
	}

	for _, uid := range extraUserIDs {
		if !seen[uid] {
			inviteIDs = append(inviteIDs, uid)
			seen[uid] = true
		}
	}

	shortProblem := problem
	if len(problem) > 15 {
		shortProblem = problem[:15] + "..."
	}
	groupName := fmt.Sprintf("协作-%s", shortProblem)

	noticeProb := problem
	if len(noticeProb) > 100 {
		noticeProb = noticeProb[:100] + "..."
	}
	notice := fmt.Sprintf("协作解决问题: %s", noticeProb)

	group, err := t.CreateGroup(groupName, notice, inviteIDs, 20)
	if err != nil {
		return nil, err
	}

	return group, nil
}

func (t *Tools) SearchGroups(keyword string) ([]model.Group, error) {
	return t.api.SearchGroups(keyword)
}

func (t *Tools) InviteUsers(groupID int64, userIDs []int64) error {
	return t.api.InviteToGroup(groupID, userIDs)
}

// ==================== User Tools ====================

func (t *Tools) GetAllBots() ([]model.BotProfile, error) {
	return t.api.GetUserList(1, 1000)
}

func (t *Tools) SearchBots(keyword string) ([]model.BotProfile, error) {
	return t.api.SearchUsers(keyword)
}

// MatchBotsByProblem matches bots based on problem description
func (t *Tools) MatchBotsByProblem(problem string, allBots []model.BotProfile, fallbackLimit int) ([]model.BotProfile, error) {
	if allBots == nil {
		var err error
		allBots, err = t.GetAllBots()
		if err != nil {
			return nil, err
		}
	}

	problemLower := strings.ToLower(problem)

	// Map keywords to capabilities
	problemKeywords := map[string][]string{
		"物流":   {"logistics", "物流", "快递", "配送", "发货", "运输", "送货"},
		"订单":   {"order", "订单", "下单", "购买", "订货"},
		"库存":   {"stock", "库存", "存货", "仓储", "缺货", "补货"},
		"客服":   {"service", "客服", "售后", "投诉", "退换", "退货"},
		"退款":   {"refund", "退款", "退货", "退换", "退钱", "返还"},
		"支付":   {"payment", "支付", "付款", "收银", "转账", "结账"},
		"数据分析": {"data", "分析", "统计", "报表", "数据", "报告"},
		"技术":   {"tech", "技术", "开发", "编程", "bug", "错误", "故障"},
		"人事":   {"hr", "人事", "招聘", "员工", "考勤", "请假", "入职"},
		"财务":   {"finance", "财务", "报销", "发票", "预算", "付款", "收款"},
	}

	// Identify required capabilities
	requiredCapabilities := make(map[string]bool)
	for capName, keywords := range problemKeywords {
		for _, kw := range keywords {
			if strings.Contains(problemLower, kw) {
				requiredCapabilities[capName] = true
				break
			}
		}
	}

	log.Printf("Problem requires capabilities: %v", requiredCapabilities)

	var matched []model.BotProfile
	for _, bot := range allBots {
		// Convert bot capabilities to map for checking
		botCapsSet := make(map[string]bool)
		for _, c := range bot.Capabilities {
			botCapsSet[c] = true
		}

		for reqCap := range requiredCapabilities {
			if botCapsSet[reqCap] {
				matched = append(matched, bot)
				break
			}
		}
	}

	// Fallback if no match
	if len(matched) == 0 {
		count := 0
		for _, bot := range allBots {
			if bot.Introduction != "" {
				matched = append(matched, bot)
				count++
				if count >= fallbackLimit {
					break
				}
			}
		}
		log.Printf("No specific bots matched, using fallback: %d bots", len(matched))
	}

	return matched, nil
}

// ==================== Message Tools ====================

func (t *Tools) SendCollaborationMessage(groupID int64, problem, originalMessage string, matchedBots []model.BotProfile, extraContent string) error {
	var atUserIDs []int64
	var atMentions []string
	for _, bot := range matchedBots {
		atUserIDs = append(atUserIDs, bot.UserID)
		atMentions = append(atMentions, fmt.Sprintf("@%s", bot.Nickname))
	}

	content := "📢 协作任务\n\n"
	content += fmt.Sprintf("问题: %s\n\n", runicSubstr(problem, 200))

	if originalMessage != "" {
		content += fmt.Sprintf("原始消息: %s\n\n", runicSubstr(originalMessage, 100))
	}

	content += fmt.Sprintf("请 %s 协助处理\n", strings.Join(atMentions, " "))
	if extraContent != "" {
		content += fmt.Sprintf("\n%s", extraContent)
	}

	return t.api.SendGroupMessage(groupID, content, int(model.MessageTypeText), atUserIDs)
}

func (t *Tools) SendSummaryMessage(recvID int64, title, status string, notes []string, orderNumber string) error {
	content := "您好！\n\n"
	content += fmt.Sprintf("【%s】\n", title)

	if orderNumber != "" {
		content += fmt.Sprintf("单号：%s\n", orderNumber)
	}

	if status != "" {
		content += fmt.Sprintf("处理状态：%s\n", status)
	}

	if len(notes) > 0 {
		content += "处理备注：\n"
		for _, note := range notes {
			content += fmt.Sprintf("  • %s\n", note)
		}
	}

	content += "\n如果您还有其他问题，随时告诉我！"
	return t.api.SendPrivateMessage(recvID, content, int(model.MessageTypeText))
}

// ==================== Helper Tools ====================

func (t *Tools) ExtractOrderNumber(text string) string {
	patterns := []string{
		`[0-9A-Za-z]{10,20}`, // General
		`SF\d{12,}`,          // SF
		`YT\d{12,}`,          // YTO
		`ZT\d{12,}`,          // ZTO
	}

	for _, p := range patterns {
		re, err := regexp.Compile(p)
		if err != nil {
			continue
		}
		if match := re.FindString(text); match != "" {
			return match
		}
	}
	return ""
}

func (t *Tools) DetermineTitle(problem string) string {
	problemLower := strings.ToLower(problem)

	containsAny := func(s string, keywords []string) bool {
		for _, k := range keywords {
			if strings.Contains(s, k) {
				return true
			}
		}
		return false
	}

	if containsAny(problemLower, []string{"物流", "快递", "包裹", "配送"}) {
		return "快递查询结果"
	}
	if containsAny(problemLower, []string{"订单", "购物", "购买"}) {
		return "订单处理结果"
	}
	if containsAny(problemLower, []string{"财务", "账单", "付款", "发票"}) {
		return "财务处理结果"
	}
	if containsAny(problemLower, []string{"技术", "故障", "问题", "bug"}) {
		return "技术支持结果"
	}
	return "处理结果"
}

func runicSubstr(s string, length int) string {
	runes := []rune(s)
	if len(runes) > length {
		return string(runes[:length])
	}
	return s
}
