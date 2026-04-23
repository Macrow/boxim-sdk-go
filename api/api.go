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
