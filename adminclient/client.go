package adminclient

import (
	"context"
	"encoding/json"
	"fmt"
	"log/slog"
	"net/http"
	"net/url"
	"strings"
	"sync"

	"github.com/solan30003/xxl-job-sdk-go/internal/transport"
	"github.com/solan30003/xxl-job-sdk-go/protocol"
)

type sessionState int

const (
	sessionAnonymous sessionState = iota
	sessionAuthenticated
	sessionExplicitlyLoggedOut
)

type requestKind int

const (
	requestRead requestKind = iota
	requestWrite
)

// Client 是 XXL-JOB Admin 管理接口客户端。
//
// Client 只封装 Job 和 JobLog 操作，不提供执行器分组、用户、Dashboard
// 或 GLUE 编辑能力。
type Client struct {
	config Config
	logger *slog.Logger
	form   *transport.FormClient

	sessionMu    sync.Mutex
	sessionState sessionState
	generation   uint64
	cookies      *transport.CookieStore
}

// New 创建 Admin Client。
//
// New 只校验配置，不发起网络请求。首次受保护操作会自动登录。
func New(cfg Config, opts ...Option) (*Client, error) {
	normalized, err := cfg.normalize()
	if err != nil {
		return nil, err
	}

	resolved := options{logger: slog.Default()}
	for _, opt := range opts {
		if opt != nil {
			opt(&resolved)
		}
	}

	cookies := transport.NewCookieStore()
	form := transport.NewFormClient(
		normalized.BaseURL,
		cookies,
		normalized.HTTPTimeout,
		normalized.MaxResponseBodySize,
		resolved.transport,
	)

	return &Client{
		config:       normalized,
		logger:       resolved.logger,
		form:         form,
		sessionState: sessionAnonymous,
		cookies:      cookies,
	}, nil
}

func (c *Client) doForm(
	ctx context.Context,
	operation string,
	action string,
	form url.Values,
	kind requestKind,
) (transport.FormResponse, error) {
	generation, err := c.ensureSession(ctx)
	if err != nil {
		return transport.FormResponse{}, err
	}

	response, err := c.form.PostForm(ctx, action, form)
	if err != nil {
		return transport.FormResponse{}, c.mapTransportError(operation, kind, err)
	}

	if isLoginRedirect(response) {
		if err := c.relogin(ctx, generation); err != nil {
			return transport.FormResponse{}, err
		}
		response, err = c.form.PostForm(ctx, action, form)
		if err != nil {
			return transport.FormResponse{}, c.mapTransportError(operation, kind, err)
		}
		if isLoginRedirect(response) {
			return transport.FormResponse{}, ErrSessionExpired
		}
	}

	if response.StatusCode < http.StatusOK || response.StatusCode >= http.StatusMultipleChoices {
		if response.StatusCode == http.StatusUnauthorized || response.StatusCode == http.StatusForbidden {
			return transport.FormResponse{}, fmt.Errorf("%w: HTTP %d", ErrUnauthorized, response.StatusCode)
		}
		return transport.FormResponse{}, &APIError{
			Operation:  operation,
			HTTPStatus: response.StatusCode,
			Code:       response.StatusCode,
			Message:    strings.TrimSpace(string(response.Body)),
		}
	}

	return response, nil
}

func (c *Client) mapTransportError(operation string, kind requestKind, err error) error {
	if kind == requestWrite {
		return fmt.Errorf("%w: %s: %v", ErrOutcomeUnknown, operation, err)
	}
	return fmt.Errorf("xxl-job admin %s: %w", operation, err)
}

func isLoginRedirect(response transport.FormResponse) bool {
	if response.StatusCode < http.StatusMultipleChoices ||
		response.StatusCode >= http.StatusBadRequest {
		return false
	}
	location, err := url.Parse(response.Location)
	if err != nil {
		return false
	}
	path := strings.TrimRight(location.Path, "/")
	if path == "" {
		return false
	}
	return strings.HasSuffix("/"+strings.TrimLeft(path, "/"), "/toLogin")
}

func callReturn[T any](
	c *Client,
	ctx context.Context,
	operation string,
	action string,
	form url.Values,
	kind requestKind,
) (T, error) {
	var zero T

	response, err := c.doForm(ctx, operation, action, form, kind)
	if err != nil {
		return zero, err
	}

	var result protocol.Return[T]
	if err := json.Unmarshal(response.Body, &result); err != nil {
		if kind == requestWrite {
			return zero, fmt.Errorf("%w: decode %s response: %v", ErrOutcomeUnknown, operation, err)
		}
		return zero, fmt.Errorf("%w: decode %s response: %v", ErrInvalidResponse, operation, err)
	}

	if result.Code != protocol.SuccessCode {
		return zero, &APIError{
			Operation:  operation,
			HTTPStatus: response.StatusCode,
			Code:       result.Code,
			Message:    result.Msg,
		}
	}
	return result.Content, nil
}

func callPage[T any](
	c *Client,
	ctx context.Context,
	operation string,
	action string,
	form url.Values,
) (Page[T], error) {
	var zero Page[T]

	response, err := c.doForm(ctx, operation, action, form, requestRead)
	if err != nil {
		return zero, err
	}

	var envelope struct {
		Code            *int            `json:"code"`
		Msg             string          `json:"msg"`
		RecordsTotal    *int            `json:"recordsTotal"`
		RecordsFiltered *int            `json:"recordsFiltered"`
		Data            json.RawMessage `json:"data"`
	}
	if err := json.Unmarshal(response.Body, &envelope); err != nil {
		return zero, fmt.Errorf("%w: decode %s response: %v", ErrInvalidResponse, operation, err)
	}
	if envelope.Code != nil {
		if *envelope.Code != protocol.SuccessCode {
			return zero, &APIError{
				Operation:  operation,
				HTTPStatus: response.StatusCode,
				Code:       *envelope.Code,
				Message:    envelope.Msg,
			}
		}
		return zero, fmt.Errorf("%w: %s returned a non-page envelope", ErrInvalidResponse, operation)
	}
	if envelope.RecordsTotal == nil || envelope.RecordsFiltered == nil || envelope.Data == nil {
		return zero, fmt.Errorf("%w: %s returned an invalid page", ErrInvalidResponse, operation)
	}

	var page Page[T]
	if err := json.Unmarshal(response.Body, &page); err != nil {
		return zero, fmt.Errorf("%w: decode %s response: %v", ErrInvalidResponse, operation, err)
	}
	return page, nil
}
