package api

import (
	"bytes"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strings"
	"sync"
	"time"

	"github.com/macrow/boxim-sdk-go/config"
	"github.com/macrow/boxim-sdk-go/model"
)

// APIResponse 通用API响应
type APIResponse struct {
	Code    int             `json:"code"`
	Message string          `json:"message"`
	Data    json.RawMessage `json:"data"`
}

// Client BoxIM API客户端
type Client struct {
	Config       *config.Config
	HttpClient   *http.Client
	mu           sync.RWMutex
	AccessToken  string
	RefreshToken string
	UserID       int64
}

// NewClient 创建API客户端
func NewClient(cfg *config.Config) *Client {
	return &Client{
		Config: cfg,
		HttpClient: &http.Client{
			Timeout: cfg.Timeout,
		},
	}
}

func (c *Client) GetAccessToken() string {
	c.mu.RLock()
	defer c.mu.RUnlock()
	return c.AccessToken
}

func (c *Client) GetRefreshToken() string {
	c.mu.RLock()
	defer c.mu.RUnlock()
	return c.RefreshToken
}

func (c *Client) GetUserID() int64 {
	c.mu.RLock()
	defer c.mu.RUnlock()
	return c.UserID
}

func (c *Client) SetTokens(accessToken, refreshToken string, userID int64) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if accessToken != "" {
		c.AccessToken = accessToken
	}
	if refreshToken != "" {
		c.RefreshToken = refreshToken
	}
	if userID != 0 {
		c.UserID = userID
	}
}

// Login 登录
func (c *Client) Login() error {
	endpoint := "/api/login"
	data := map[string]interface{}{
		"userName": c.Config.Username,
		"password": c.Config.Password,
		"terminal": 2, // PC
	}

	var respData map[string]interface{}
	if err := c.request("POST", endpoint, data, nil, false, &respData); err != nil {
		return err
	}

	var newAccessToken, newRefreshToken string
	var newUserID int64

	if token, ok := respData["accessToken"].(string); ok {
		newAccessToken = token
		// 解析Token获取UserID
		newUserID = c.parseUserIDFromToken(token)
	}
	if token, ok := respData["refreshToken"].(string); ok {
		newRefreshToken = token
	}

	c.SetTokens(newAccessToken, newRefreshToken, newUserID)

	return nil
}

func (c *Client) parseUserIDFromToken(token string) int64 {
	parts := strings.Split(token, ".")
	if len(parts) != 3 {
		return 0
	}
	payload, err := base64.RawURLEncoding.DecodeString(parts[1])
	if err != nil {
		return 0
	}
	var claims map[string]interface{}
	if err := json.Unmarshal(payload, &claims); err == nil {
		if uid, ok := claims["userId"].(float64); ok {
			return int64(uid)
		} else if sub, ok := claims["sub"].(float64); ok {
			return int64(sub)
		}
	}
	return 0
}

// request 发送HTTP请求
func (c *Client) request(method, endpoint string, bodyData interface{}, queryParams map[string]string, requireAuth bool, result interface{}) error {
	return c.requestWithRetries(method, endpoint, bodyData, queryParams, requireAuth, result, 0)
}

func (c *Client) requestWithRetries(method, endpoint string, bodyData interface{}, queryParams map[string]string, requireAuth bool, result interface{}, retries int) error {
	fullURL := fmt.Sprintf("%s%s", c.Config.PlatformURL, endpoint)

	var bodyReader io.Reader
	if bodyData != nil {
		jsonBytes, err := json.Marshal(bodyData)
		if err != nil {
			return err
		}
		bodyReader = bytes.NewBuffer(jsonBytes)
	}

	req, err := http.NewRequest(method, fullURL, bodyReader)
	if err != nil {
		return err
	}

	if queryParams != nil {
		q := req.URL.Query()
		for k, v := range queryParams {
			q.Add(k, v)
		}
		req.URL.RawQuery = q.Encode()
	}

	req.Header.Set("Content-Type", "application/json")
	if requireAuth {
		token := c.GetAccessToken()
		if token != "" {
			req.Header.Set("accessToken", token)
		}
	}

	resp, err := c.HttpClient.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()

	respBody, err := io.ReadAll(resp.Body)
	if err != nil {
		return err
	}

	if resp.StatusCode == 401 && retries < c.Config.MaxRetries {
		if err := c.Login(); err == nil {
			return c.requestWithRetries(method, endpoint, bodyData, queryParams, requireAuth, result, retries+1)
		}
	}

	if resp.StatusCode != http.StatusOK {
		return fmt.Errorf("HTTP error: %d - %s", resp.StatusCode, string(respBody))
	}

	var apiResp APIResponse
	if err := json.Unmarshal(respBody, &apiResp); err != nil {
		return fmt.Errorf("failed to decode response: %w", err)
	}

	if apiResp.Code != 200 {
		if (strings.Contains(apiResp.Message, "未登录") || apiResp.Code == 401) && retries < c.Config.MaxRetries {
			if err := c.Login(); err == nil {
				return c.requestWithRetries(method, endpoint, bodyData, queryParams, requireAuth, result, retries+1)
			}
		}
		return fmt.Errorf("API error (%d): %s", apiResp.Code, apiResp.Message)
	}

	if result != nil && len(apiResp.Data) > 0 {
		if err := json.Unmarshal(apiResp.Data, result); err != nil {
			return err
		}
	}

	return nil
}

// SendGroupMessage 发送群消息
func (c *Client) SendGroupMessage(groupID int64, content string, msgType int, atUserIDs []int64) error {
	endpoint := "/api/message/group/send"
	data := map[string]interface{}{
		"tmpId":   fmt.Sprintf("%d", time.Now().UnixMilli()),
		"content": content,
		"type":    msgType,
		"groupId": groupID,
	}
	if len(atUserIDs) > 0 {
		data["atUserIds"] = atUserIDs
	}
	return c.request("POST", endpoint, data, nil, true, nil)
}

// SendPrivateMessage 发送私聊消息
func (c *Client) SendPrivateMessage(recvID int64, content string, msgType int) error {
	endpoint := "/api/message/private/send"
	data := map[string]interface{}{
		"tmpId":   fmt.Sprintf("%d", time.Now().UnixMilli()),
		"content": content,
		"type":    msgType,
		"recvId":  recvID,
	}
	return c.request("POST", endpoint, data, nil, true, nil)
}

// GetUserList 获取用户列表
func (c *Client) GetUserList(page, size int) ([]model.BotProfile, error) {
	endpoint := "/api/user/list"
	params := map[string]string{
		"current": fmt.Sprintf("%d", page),
		"size":    fmt.Sprintf("%d", size),
	}

	// API returns either list or object with records
	// Using RawMessage to inspect
	var rawData json.RawMessage
	if err := c.request("GET", endpoint, nil, params, true, &rawData); err != nil {
		return nil, err
	}

	// Try parsing as list
	var list []map[string]interface{}
	if err := json.Unmarshal(rawData, &list); err == nil {
		return parseUserList(list), nil
	}

	// Try parsing as object with records
	var pageResp struct {
		Records []map[string]interface{} `json:"records"`
	}
	if err := json.Unmarshal(rawData, &pageResp); err == nil {
		return parseUserList(pageResp.Records), nil
	}

	return nil, nil
}

func parseUserList(list []map[string]interface{}) []model.BotProfile {
	var bots []model.BotProfile
	for _, item := range list {
		sig, _ := item["signature"].(string)
		if sig == "" {
			continue
		}

		id, _ := item["id"].(float64)
		userName, _ := item["userName"].(string)
		nickName, _ := item["nickName"].(string)
		if nickName == "" {
			nickName = userName
		}
		avatar, _ := item["headImage"].(string)

		bots = append(bots, model.BotProfile{
			UserID:       int64(id),
			Username:     userName,
			Nickname:     nickName,
			Introduction: sig,
			Avatar:       avatar,
		})
	}
	return bots
}

// GetGroupList 获取群组列表 (Search uses this internally in Python sdk)
func (c *Client) GetGroupList(page, size int) ([]model.Group, error) {
	endpoint := "/api/group/list"
	data := map[string]interface{}{
		"current": page,
		"size":    size,
	}

	// API uses POST for group list in Python SDK code: `data = await self._request("POST", endpoint, data={"current": 1, "size": 100})`
	var rawData json.RawMessage
	if err := c.request("POST", endpoint, data, nil, true, &rawData); err != nil {
		return nil, err
	}

	var records []model.Group
	// Similar handling for list vs object
	if strings.HasPrefix(string(rawData), "[") {
		json.Unmarshal(rawData, &records)
	} else {
		var pageResp struct {
			Records []model.Group `json:"records"`
		}
		json.Unmarshal(rawData, &pageResp)
		records = pageResp.Records
	}
	return records, nil
}

// CreateGroup 创建群组
func (c *Client) CreateGroup(name, notice string, inviteIDs []int64) (*model.Group, error) {
	endpoint := "/api/group/create"
	data := map[string]interface{}{
		"name":      name,
		"notice":    notice,
		"inviteIds": inviteIDs,
	}
	// The API returns the group object directly according to Python SDK
	var group model.Group
	// Python: return Group.from_api_response(result)
	if err := c.request("POST", endpoint, data, nil, true, &group); err != nil {
		return nil, err
	}
	return &group, nil
}

// SearchGroups 搜索群组 (By listing and filtering client side as Python SDK does)
func (c *Client) SearchGroups(keyword string) ([]model.Group, error) {
	groups, err := c.GetGroupList(1, 100)
	if err != nil {
		return nil, err
	}

	var matched []model.Group
	lowerKeyword := strings.ToLower(keyword)
	for _, g := range groups {
		if strings.Contains(strings.ToLower(g.Name), lowerKeyword) {
			matched = append(matched, g)
		}
	}
	return matched, nil
}

// SearchUsers 搜索用户 (By listing and filtering)
func (c *Client) SearchUsers(keyword string) ([]model.BotProfile, error) {
	// Python SDK fetches size=1000 for search
	users, err := c.GetUserList(1, 1000)
	if err != nil {
		return nil, err
	}

	var matched []model.BotProfile
	lowerKeyword := strings.ToLower(keyword)
	for _, u := range users {
		if strings.Contains(strings.ToLower(u.Username), lowerKeyword) ||
			strings.Contains(strings.ToLower(u.Nickname), lowerKeyword) ||
			strings.Contains(strings.ToLower(u.Introduction), lowerKeyword) {
			matched = append(matched, u)
		}
	}
	return matched, nil
}

// InviteToGroup 邀请用户进群
func (c *Client) InviteToGroup(groupID int64, userIDs []int64) error {
	endpoint := "/api/group/invite"
	data := map[string]interface{}{
		"groupId":   groupID,
		"friendIds": userIDs,
	}
	return c.request("POST", endpoint, data, nil, true, nil)
}

// GetGroupMessages 获取群消息历史
func (c *Client) GetGroupMessages(groupID int64, page, size int) ([]model.Message, error) {
	endpoint := "/api/message/group/list"
	data := map[string]interface{}{
		"groupId": groupID,
		"current": page,
		"size":    size,
	}

	// API uses POST for group messages in Python SDK: `data = await self._request("POST", endpoint, data=data)`
	var rawData json.RawMessage
	if err := c.request("POST", endpoint, data, nil, true, &rawData); err != nil {
		return nil, err
	}

	var records []model.Message
	if strings.HasPrefix(string(rawData), "[") {
		json.Unmarshal(rawData, &records)
	} else {
		var pageResp struct {
			Records []model.Message `json:"records"`
		}
		json.Unmarshal(rawData, &pageResp)
		records = pageResp.Records
	}
	return records, nil
}
