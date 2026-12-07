package transport

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"math/rand/v2"
	"net/http"
	"time"

	"github.com/solan30003/xxl-job-sdk-go/protocol"
)

const maxResponseBodyBytes = 4 << 20

// Doer 抽象底层 HTTP 客户端，便于测试和宿主应用注入自定义连接池。
type Doer interface {
	Do(*http.Request) (*http.Response, error)
}

// Client 负责 Executor 到 Admin 的 HTTP 通信。
type Client struct {
	endpoints   []string
	accessToken string
	doer        Doer
}

// NewClient 创建带随机节点选择和 AccessToken 的 Admin 客户端。
func NewClient(endpoints []string, accessToken string, timeout time.Duration, doer Doer) (*Client, error) {
	if len(endpoints) == 0 {
		return nil, fmt.Errorf("at least one admin url is required")
	}
	if timeout <= 0 {
		timeout = 10 * time.Second
	}

	normalized := make([]string, 0, len(endpoints))
	for _, endpoint := range endpoints {
		value, err := NormalizeBaseURL(endpoint)
		if err != nil {
			return nil, err
		}
		normalized = append(normalized, value)
	}

	if doer == nil {
		doer = &http.Client{
			Timeout: timeout,
			CheckRedirect: func(_ *http.Request, _ []*http.Request) error {
				// 不自动跟随重定向，避免把 XXL-JOB-ACCESS-TOKEN 发送到
				// 未配置的目标地址。
				return http.ErrUseLastResponse
			},
		}
	}

	return &Client{
		endpoints:   normalized,
		accessToken: accessToken,
		doer:        doer,
	}, nil
}

// PostJSON 向随机选择的 Admin 节点发送 JSON，并解码通用响应。
func (c *Client) PostJSON(ctx context.Context, action string, body any, out any) (err error) {
	defer func() {
		if recovered := recover(); recovered != nil {
			err = fmt.Errorf("http client panic while posting %s: %v", action, recovered)
		}
	}()

	if ctx == nil {
		ctx = context.Background()
	}

	var payload bytes.Buffer
	if err := json.NewEncoder(&payload).Encode(body); err != nil {
		return fmt.Errorf("encode request body: %w", err)
	}

	endpoint := c.endpoints[rand.IntN(len(c.endpoints))]
	target, err := JoinAction(endpoint, action)
	if err != nil {
		return err
	}

	request, err := http.NewRequestWithContext(ctx, http.MethodPost, target, &payload)
	if err != nil {
		return fmt.Errorf("create request: %w", err)
	}
	request.Header.Set("Content-Type", "application/json;charset=UTF-8")
	if c.accessToken != "" {
		request.Header.Set(protocol.AccessTokenHeader, c.accessToken)
	}

	response, err := c.doer.Do(request)
	if err != nil {
		return fmt.Errorf("post %s: %w", action, err)
	}
	defer response.Body.Close()

	if response.StatusCode < http.StatusOK || response.StatusCode >= http.StatusMultipleChoices {
		message, _ := io.ReadAll(io.LimitReader(response.Body, 1024))
		return fmt.Errorf("post %s returned status %d: %s", action, response.StatusCode, string(message))
	}

	if out == nil {
		_, _ = io.Copy(io.Discard, io.LimitReader(response.Body, maxResponseBodyBytes))
		return nil
	}
	limitedBody := io.LimitReader(response.Body, maxResponseBodyBytes)
	if err := json.NewDecoder(limitedBody).Decode(out); err != nil {
		return fmt.Errorf("decode %s response: %w", action, err)
	}
	return nil
}
