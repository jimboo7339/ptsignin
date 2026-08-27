// 来自Trae: 访问鉴权——支持环境变量密码、首次设置密码、会话过期重登、页面改密
// 设计：纯标准库实现，密码用 salt+sha256 存储，会话存内存(重启需重新登录) 来自Trae
package server

import (
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"net/http"
	"os"
	"strings"
	"time"

	"ptsignin/internal/model"
	"ptsignin/internal/store"
)

// sessionTTL 会话空闲过期时间：超过该时长未访问需重新登录 来自Trae
const sessionTTL = 12 * time.Hour

// envPassword 读取环境变量 PTSIGNIN_PASSWORD；设置后以环境变量为密码，禁止页面改密 来自Trae
func envPassword() string {
	return strings.TrimSpace(os.Getenv("PTSIGNIN_PASSWORD"))
}

// authMode 返回当前鉴权模式：env(环境变量) / stored(已设密码) / none(首次未设) 来自Trae
func authMode() string {
	if envPassword() != "" {
		return "env"
	}
	a, _ := store.GetAuth()
	if a.PasswordHash != "" && a.Salt != "" {
		return "stored"
	}
	return "none"
}

// hashPassword 用盐+密码计算 sha256 十六进制哈希 来自Trae
func hashPassword(password, salt string) string {
	sum := sha256.Sum256([]byte(salt + ":" + password))
	return hex.EncodeToString(sum[:])
}

// randomHex 生成 n 字节的随机十六进制串(用于盐/会话 token) 来自Trae
func randomHex(n int) string {
	b := make([]byte, n)
	_, _ = rand.Read(b)
	return hex.EncodeToString(b)
}

// issueSession 创建会话 token 并写入内存表，返回 token 来自Trae
func (s *Server) issueSession() string {
	token := randomHex(32)
	s.mu.Lock()
	s.sessions[token] = time.Now().Add(sessionTTL)
	s.mu.Unlock()
	return token
}

// validSession 校验 token：有效则滑动续期并返回 true，过期/不存在返回 false 来自Trae
func (s *Server) validSession(token string) bool {
	if token == "" {
		return false
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	exp, ok := s.sessions[token]
	if !ok || time.Now().After(exp) {
		delete(s.sessions, token)
		return false
	}
	// 滑动续期：活跃用户保持登录，闲置超过 TTL 才需重登 来自Trae
	s.sessions[token] = time.Now().Add(sessionTTL)
	return true
}

// revokeSession 注销会话 来自Trae
func (s *Server) revokeSession(token string) {
	s.mu.Lock()
	delete(s.sessions, token)
	s.mu.Unlock()
}

// tokenFromRequest 从 Cookie 中提取 pt_token 来自Trae
func tokenFromRequest(r *http.Request) string {
	c, err := r.Cookie("pt_token")
	if err != nil {
		return ""
	}
	return c.Value
}

// apiTokenFromRequest 从 Authorization: Bearer 或 X-API-Token 头提取 API 令牌 来自Trae
func apiTokenFromRequest(r *http.Request) string {
	if h := r.Header.Get("Authorization"); strings.HasPrefix(h, "Bearer ") {
		return strings.TrimPrefix(h, "Bearer ")
	}
	return strings.TrimSpace(r.Header.Get("X-API-Token"))
}

// validAPIToken 校验请求中的 API 令牌是否匹配设置中的令牌 来自Trae
func validAPIToken(r *http.Request) bool {
	tok := apiTokenFromRequest(r)
	if tok == "" {
		return false
	}
	st, err := store.GetSettings()
	if err != nil {
		return false
	}
	return st.APIToken != "" && tok == st.APIToken
}

// setSessionCookie 写入会话 Cookie(HttpOnly, SameSite=Lax) 来自Trae
func setSessionCookie(w http.ResponseWriter, token string) {
	http.SetCookie(w, &http.Cookie{
		Name:     "pt_token",
		Value:    token,
		Path:     "/",
		MaxAge:   int(sessionTTL.Seconds()),
		HttpOnly: true,
		SameSite: http.SameSiteLaxMode,
	})
}

// clearSessionCookie 清除会话 Cookie 来自Trae
func clearSessionCookie(w http.ResponseWriter) {
	http.SetCookie(w, &http.Cookie{
		Name:     "pt_token",
		Value:    "",
		Path:     "/",
		MaxAge:   -1,
		HttpOnly: true,
		SameSite: http.SameSiteLaxMode,
	})
}

// verifyPassword 校验密码：env 模式比环境变量，stored 模式比哈希 来自Trae
func verifyPassword(password string) bool {
	if ep := envPassword(); ep != "" {
		return password == ep
	}
	a, _ := store.GetAuth()
	if a.PasswordHash == "" || a.Salt == "" {
		return false
	}
	return hashPassword(password, a.Salt) == a.PasswordHash
}

// requireAuth 鉴权中间件：未登录返回 401，前端据此弹出登录遮罩 来自Trae
// 接受两种凭据：会话 Cookie(浏览器页面) 或 API 令牌(浏览器扩展/curl) 来自Trae
func (s *Server) requireAuth(h http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if s.validSession(tokenFromRequest(r)) || validAPIToken(r) {
			h(w, r)
			return
		}
		w.Header().Set("Content-Type", "application/json; charset=utf-8")
		w.WriteHeader(http.StatusUnauthorized)
		_, _ = w.Write([]byte(`{"error":"未登录或会话已过期"}`))
	}
}

// --- 鉴权接口(公开，无需登录) ---

// handleAuthStatus 返回鉴权状态：是否需要首次设置、模式、当前是否已登录 来自Trae
func (s *Server) handleAuthStatus(w http.ResponseWriter, r *http.Request) {
	mode := authMode()
	writeJSON(w, 200, map[string]any{
		"need_setup": mode == "none",                       // 首次访问需设置密码 来自Trae
		"mode":       mode,                                 // env / stored / none 来自Trae
		"logged_in":  s.validSession(tokenFromRequest(r)) || validAPIToken(r), // 当前会话是否有效 来自Trae
		"env_pw":     envPassword() != "",                // 是否走环境变量密码(只告知是/否) 来自Trae
	})
}

// handleRegenerateAPIToken 重新生成 API 令牌(浏览器扩展等需重新填入) 来自Trae
func (s *Server) handleRegenerateAPIToken(w http.ResponseWriter, r *http.Request) {
	st, err := store.GetSettings()
	if err != nil {
		errorJSON(w, 500, err.Error())
		return
	}
	st.APIToken = randomHex(20)
	if err := store.SaveSettings(st); err != nil {
		errorJSON(w, 500, err.Error())
		return
	}
	writeJSON(w, 200, map[string]string{"api_token": st.APIToken})
}

// handleAuthLogin 登录：校验密码并下发会话 Cookie 来自Trae
func (s *Server) handleAuthLogin(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Password string `json:"password"`
	}
	if err := readJSON(r, &req); err != nil {
		errorJSON(w, 400, "参数无效: "+err.Error())
		return
	}
	if !verifyPassword(req.Password) {
		errorJSON(w, 401, "密码错误")
		return
	}
	token := s.issueSession()
	setSessionCookie(w, token)
	writeJSON(w, 200, map[string]any{"ok": true})
}

// handleAuthSetup 首次设置密码：仅在 none 模式可用，设置后自动登录 来自Trae
func (s *Server) handleAuthSetup(w http.ResponseWriter, r *http.Request) {
	if authMode() != "none" {
		errorJSON(w, 403, "密码已存在(环境变量或已设置)，无需重复设置")
		return
	}
	var req struct {
		Password string `json:"password"`
	}
	if err := readJSON(r, &req); err != nil {
		errorJSON(w, 400, "参数无效: "+err.Error())
		return
	}
	if len(req.Password) < 6 {
		errorJSON(w, 400, "密码至少 6 位")
		return
	}
	salt := randomHex(16)
	if err := store.SaveAuth(model.Auth{
		PasswordHash: hashPassword(req.Password, salt),
		Salt:         salt,
	}); err != nil {
		errorJSON(w, 500, err.Error())
		return
	}
	token := s.issueSession()
	setSessionCookie(w, token)
	writeJSON(w, 200, map[string]any{"ok": true})
}

// handleAuthLogout 注销当前会话 来自Trae
func (s *Server) handleAuthLogout(w http.ResponseWriter, r *http.Request) {
	s.revokeSession(tokenFromRequest(r))
	clearSessionCookie(w)
	writeJSON(w, 200, map[string]any{"ok": true})
}

// handleAuthChangePassword 修改密码(仅 stored 模式可用，env 模式禁止) 来自Trae
func (s *Server) handleAuthChangePassword(w http.ResponseWriter, r *http.Request) {
	if envPassword() != "" {
		errorJSON(w, 403, "当前为环境变量密码模式，请修改 PTSIGNIN_PASSWORD 环境变量")
		return
	}
	var req struct {
		Old string `json:"old"`
		New string `json:"new"`
	}
	if err := readJSON(r, &req); err != nil {
		errorJSON(w, 400, "参数无效: "+err.Error())
		return
	}
	if !verifyPassword(req.Old) {
		errorJSON(w, 401, "原密码错误")
		return
	}
	if len(req.New) < 6 {
		errorJSON(w, 400, "新密码至少 6 位")
		return
	}
	salt := randomHex(16)
	if err := store.SaveAuth(model.Auth{
		PasswordHash: hashPassword(req.New, salt),
		Salt:         salt,
	}); err != nil {
		errorJSON(w, 500, err.Error())
		return
	}
	// 改密后重新签发会话，避免被踢出 来自Trae
	token := s.issueSession()
	setSessionCookie(w, token)
	writeJSON(w, 200, map[string]any{"ok": true})
}
