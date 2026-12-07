package transport

import (
	"net/http"
	"net/http/cookiejar"
	"net/url"
	"sync"
)

// CookieStore 是可由 Client 显式清理的内存 Cookie Jar。
//
// 标准库 cookiejar.Jar 没有 Clear 方法，显式退出时无法只移除本地会话。
// CookieStore 保持自身指针不变，通过替换内部 Jar 实现安全清理。
type CookieStore struct {
	mu  sync.RWMutex
	jar http.CookieJar
}

// NewCookieStore 创建不允许持久化的内存 CookieStore。
func NewCookieStore() *CookieStore {
	jar, _ := cookiejar.New(nil)
	return &CookieStore{jar: jar}
}

// SetCookies 实现 http.CookieJar。
func (s *CookieStore) SetCookies(u *url.URL, cookies []*http.Cookie) {
	s.mu.RLock()
	jar := s.jar
	s.mu.RUnlock()
	jar.SetCookies(u, cookies)
}

// Cookies 实现 http.CookieJar。
func (s *CookieStore) Cookies(u *url.URL) []*http.Cookie {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return s.jar.Cookies(u)
}

// Clear 移除全部 Cookie。
func (s *CookieStore) Clear() {
	jar, _ := cookiejar.New(nil)
	s.mu.Lock()
	s.jar = jar
	s.mu.Unlock()
}
