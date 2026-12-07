package transport

import (
	"context"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"time"
)

// ErrResponseTooLarge 表示管理端返回体超过配置上限。
var ErrResponseTooLarge = fmt.Errorf("admin response body exceeds limit")

// FormResponse 是管理端表单请求的受限原始响应。
type FormResponse struct {
	StatusCode int
	Header     http.Header
	Body       []byte
	Location   string
}

// FormClient 负责 Admin 管理接口的表单请求。
//
// 管理接口返回 302 时本 Client 不自动跟随重定向，以便上层识别登录失效。
type FormClient struct {
	baseURL     string
	httpClient  *http.Client
	maxBodySize int64
}

// NewFormClient 创建管理端表单客户端。
func NewFormClient(
	baseURL string,
	jar http.CookieJar,
	timeout time.Duration,
	maxBodySize int64,
	roundTripper http.RoundTripper,
) *FormClient {
	if timeout <= 0 {
		timeout = 10 * time.Second
	}
	if maxBodySize <= 0 {
		maxBodySize = 4 << 20
	}

	httpClient := &http.Client{
		Timeout: timeout,
		Jar:     jar,
		CheckRedirect: func(_ *http.Request, _ []*http.Request) error {
			return http.ErrUseLastResponse
		},
		Transport: roundTripper,
	}

	return &FormClient{
		baseURL:     baseURL,
		httpClient:  httpClient,
		maxBodySize: maxBodySize,
	}
}

// PostForm 向 Admin 管理接口发送 application/x-www-form-urlencoded 请求。
func (c *FormClient) PostForm(
	ctx context.Context,
	action string,
	form url.Values,
) (result FormResponse, err error) {
	defer func() {
		if recovered := recover(); recovered != nil {
			result = FormResponse{}
			err = fmt.Errorf("form transport panic while posting %s: %v", action, recovered)
		}
	}()

	if ctx == nil {
		ctx = context.Background()
	}

	target, err := JoinAction(c.baseURL, action)
	if err != nil {
		return FormResponse{}, err
	}

	request, err := http.NewRequestWithContext(
		ctx,
		http.MethodPost,
		target,
		strings.NewReader(form.Encode()),
	)
	if err != nil {
		return FormResponse{}, fmt.Errorf("create form request: %w", err)
	}
	request.Header.Set("Content-Type", "application/x-www-form-urlencoded; charset=UTF-8")

	response, err := c.httpClient.Do(request)
	if err != nil {
		return FormResponse{}, fmt.Errorf("post form %s: %w", action, err)
	}
	defer response.Body.Close()

	body, err := io.ReadAll(io.LimitReader(response.Body, c.maxBodySize+1))
	if err != nil {
		return FormResponse{}, fmt.Errorf("read form response: %w", err)
	}
	if int64(len(body)) > c.maxBodySize {
		return FormResponse{}, ErrResponseTooLarge
	}

	return FormResponse{
		StatusCode: response.StatusCode,
		Header:     response.Header.Clone(),
		Body:       body,
		Location:   response.Header.Get("Location"),
	}, nil
}
