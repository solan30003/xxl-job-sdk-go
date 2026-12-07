package adminclient

import (
	"context"
	"encoding/json"
	"fmt"
	"log/slog"
	"net/http"
	"net/url"

	"github.com/solan30003/xxl-job-sdk-go/protocol"
)

// Login 显式登录 Admin。
//
// 登录成功会替换当前内存 Cookie，并恢复自动会话能力。
func (c *Client) Login(ctx context.Context) error {
	c.sessionMu.Lock()
	defer c.sessionMu.Unlock()
	return c.loginLocked(ctx)
}

// Logout 显式退出并清除内存 Cookie。
//
// 即使远程调用失败，本地 Cookie 和会话状态也会被清理。
func (c *Client) Logout(ctx context.Context) error {
	c.sessionMu.Lock()
	defer c.sessionMu.Unlock()

	response, requestErr := c.form.PostForm(ctx, "/logout", url.Values{})

	c.cookies.Clear()
	c.sessionState = sessionExplicitlyLoggedOut
	c.generation++

	if requestErr != nil {
		return fmt.Errorf("logout xxl-job admin: %w", requestErr)
	}
	if response.StatusCode < http.StatusOK || response.StatusCode >= http.StatusMultipleChoices {
		return &APIError{
			Operation:  "logout",
			HTTPStatus: response.StatusCode,
			Code:       response.StatusCode,
		}
	}

	var result protocol.Return[string]
	if err := json.Unmarshal(response.Body, &result); err != nil {
		return fmt.Errorf("%w: decode logout response: %v", ErrInvalidResponse, err)
	}
	if result.Code != protocol.SuccessCode {
		return &APIError{
			Operation:  "logout",
			HTTPStatus: response.StatusCode,
			Code:       result.Code,
			Message:    result.Msg,
		}
	}
	return nil
}

func (c *Client) ensureSession(ctx context.Context) (uint64, error) {
	c.sessionMu.Lock()
	defer c.sessionMu.Unlock()

	switch c.sessionState {
	case sessionAuthenticated:
		return c.generation, nil
	case sessionExplicitlyLoggedOut:
		return 0, ErrLoggedOut
	}

	if err := c.loginLocked(ctx); err != nil {
		return 0, err
	}
	return c.generation, nil
}

func (c *Client) relogin(ctx context.Context, observedGeneration uint64) error {
	c.sessionMu.Lock()
	defer c.sessionMu.Unlock()

	if c.sessionState == sessionExplicitlyLoggedOut {
		return ErrLoggedOut
	}
	if c.sessionState == sessionAuthenticated && c.generation != observedGeneration {
		return nil
	}
	return c.loginLocked(ctx)
}

func (c *Client) loginLocked(ctx context.Context) error {
	if c.config.Username == "" || c.config.Password == "" {
		return ErrAuthNotConfigured
	}

	form := url.Values{
		"userName": {c.config.Username},
		"password": {c.config.Password},
	}
	if c.config.RememberLogin {
		form.Set("ifRemember", "on")
	}

	response, err := c.form.PostForm(ctx, "/login", form)
	if err != nil {
		return fmt.Errorf("login xxl-job admin: %w", err)
	}
	if response.StatusCode < http.StatusOK || response.StatusCode >= http.StatusMultipleChoices {
		return fmt.Errorf("%w: HTTP %d", ErrUnauthorized, response.StatusCode)
	}

	var result protocol.Return[string]
	if err := json.Unmarshal(response.Body, &result); err != nil {
		return fmt.Errorf("%w: decode login response: %v", ErrInvalidResponse, err)
	}
	if result.Code != protocol.SuccessCode {
		return fmt.Errorf("%w: %s", ErrUnauthorized, result.Msg)
	}

	c.sessionState = sessionAuthenticated
	c.generation++
	c.logger.Debug(
		"logged in xxl-job admin",
		slog.String("baseURL", c.config.BaseURL),
		slog.Uint64("sessionGeneration", c.generation),
	)
	return nil
}
