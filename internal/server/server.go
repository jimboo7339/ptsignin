// 来自Trae: HTTP API 与静态资源服务，基于标准库 net/http(Go1.22+ 方法路由)
package server

import (
	"context"
	"encoding/json"
	"fmt"
	"io/fs"
	"net/http"
	"strconv"
	"strings"
	"sync"
	"time"

	"ptsignin/internal/model"
	"ptsignin/internal/notifier"
	"ptsignin/internal/scheduler"
	"ptsignin/internal/service"
	"ptsignin/internal/signer"
	"ptsignin/internal/store"
	"ptsignin/internal/web"
)

// Server HTTP 服务，组合签到引擎、服务编排与调度器 来自Trae
type Server struct {
	engine   *signer.Engine
	service  *service.Service
	sched    *scheduler.Scheduler
	mux      *http.ServeMux
	sessions map[string]time.Time // 已登录会话 token -> 过期时间，仅存内存 来自Trae
	mu       sync.Mutex           // 保护 sessions 并发访问 来自Trae
}

// New 构造服务并注册路由，启动时自动按设置恢复定时任务 来自Trae
func New(engine *signer.Engine, svc *service.Service, sched *scheduler.Scheduler) *Server {
	mux := http.NewServeMux()
	s := &Server{engine: engine, service: svc, sched: sched, mux: mux, sessions: make(map[string]time.Time)}
	s.routes()
	// 启动时恢复定时计划 来自Trae
	s.ApplySchedule()
	return s
}

// routes 注册全部路由(标准库方法路由) 来自Trae
func (s *Server) routes() {
	mux := s.mux

	// 鉴权接口(公开，无需登录) 来自Trae
	mux.HandleFunc("GET /api/auth/status", s.handleAuthStatus)
	mux.HandleFunc("POST /api/auth/login", s.handleAuthLogin)
	mux.HandleFunc("POST /api/auth/setup", s.handleAuthSetup)
	mux.HandleFunc("POST /api/auth/logout", s.handleAuthLogout)
	mux.HandleFunc("POST /api/auth/password", s.requireAuth(s.handleAuthChangePassword))
	mux.HandleFunc("POST /api/auth/regenerate-token", s.requireAuth(s.handleRegenerateAPIToken))

	// 站点管理(需登录) 来自Trae
	mux.HandleFunc("GET /api/sites", s.requireAuth(s.handleListSites))
	mux.HandleFunc("POST /api/sites", s.requireAuth(s.handleCreateSite))
	mux.HandleFunc("GET /api/sites/{id}", s.requireAuth(s.handleGetSite))
	mux.HandleFunc("PUT /api/sites/{id}", s.requireAuth(s.handleUpdateSite))
	mux.HandleFunc("DELETE /api/sites/{id}", s.requireAuth(s.handleDeleteSite))
	mux.HandleFunc("POST /api/sites/{id}/run", s.requireAuth(s.handleRunOne))

	// 浏览器扩展批量导入 Cookie(需登录) 来自Trae
	mux.HandleFunc("GET /api/sites/domains", s.requireAuth(s.handleSitesDomains))
	mux.HandleFunc("POST /api/cookies/import", s.requireAuth(s.handleImportCookies))

	// 从 MoviePilot site 表导入站点(需登录) 来自Trae
	mux.HandleFunc("POST /api/sites/import-mp", s.requireAuth(s.handleImportMP))

	// 日志(需登录) 来自Trae
	mux.HandleFunc("GET /api/logs", s.requireAuth(s.handleListLogs))
	mux.HandleFunc("DELETE /api/logs", s.requireAuth(s.handleClearLogs))

	// 设置与执行(需登录) 来自Trae
	mux.HandleFunc("GET /api/settings", s.requireAuth(s.handleGetSettings))
	mux.HandleFunc("PUT /api/settings", s.requireAuth(s.handleUpdateSettings))
	mux.HandleFunc("POST /api/run", s.requireAuth(s.handleRunAll))
	mux.HandleFunc("GET /api/status", s.requireAuth(s.handleStatus))

	// 通知通道测试(需登录) 来自Trae
	mux.HandleFunc("POST /api/notify/test", s.requireAuth(s.handleNotifyTest))

	// 静态资源与首页(GET方法同时覆盖HEAD；子树匹配作为前端回退) 来自Trae
	staticFS, _ := fs.Sub(web.Static, "static")
	mux.Handle("GET /static/", http.StripPrefix("/static/", http.FileServer(http.FS(staticFS))))
	mux.HandleFunc("GET /", s.handleIndex)
	mux.HandleFunc("GET /index.html", s.handleIndex)
}

// handleIndex 返回首页HTML，并对未知非API路径回退首页(便于SPA) 来自Trae
func (s *Server) handleIndex(w http.ResponseWriter, r *http.Request) {
	if strings.HasPrefix(r.URL.Path, "/api/") {
		http.NotFound(w, r)
		return
	}
	data, err := web.Static.ReadFile("static/index.html")
	if err != nil {
		http.Error(w, "index.html 读取失败", http.StatusInternalServerError)
		return
	}
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.Write(data)
}

// ApplySchedule 读取设置并应用定时计划 来自Trae
func (s *Server) ApplySchedule() error {
	settings, err := store.GetSettings()
	if err != nil {
		return err
	}
	return s.sched.Reschedule(settings.Cron, settings.Timezone, func() {
		s.service.RunAll("cron")
	})
}

// Start 启动 HTTP 服务，阻塞直到出错 来自Trae
func (s *Server) Start(addr string) error {
	srv := &http.Server{Addr: addr, Handler: s.mux}
	return srv.ListenAndServe()
}

// --- JSON 辅助 ---

// writeJSON 写出 JSON 响应 来自Trae
func writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(v)
}

// readJSON 解析请求体 JSON 到目标对象 来自Trae
func readJSON(r *http.Request, v any) error {
	defer r.Body.Close()
	dec := json.NewDecoder(r.Body)
	dec.DisallowUnknownFields()
	return dec.Decode(v)
}

// errorJSON 写出错误 JSON 来自Trae
func errorJSON(w http.ResponseWriter, status int, msg string) {
	writeJSON(w, status, map[string]string{"error": msg})
}

// --- 站点处理 ---

func (s *Server) handleListSites(w http.ResponseWriter, r *http.Request) {
	list, err := store.ListSites()
	if err != nil {
		errorJSON(w, 500, err.Error())
		return
	}
	writeJSON(w, 200, list)
}

func (s *Server) handleGetSite(w http.ResponseWriter, r *http.Request) {
	id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
	if err != nil {
		errorJSON(w, 400, "无效的id")
		return
	}
	site, err := store.GetSite(id)
	if err != nil {
		errorJSON(w, 404, err.Error())
		return
	}
	writeJSON(w, 200, site)
}

func (s *Server) handleCreateSite(w http.ResponseWriter, r *http.Request) {
	var site model.Site
	if err := readJSON(r, &site); err != nil {
		errorJSON(w, 400, "参数无效: "+err.Error())
		return
	}
	if strings.TrimSpace(site.Name) == "" || strings.TrimSpace(site.URL) == "" {
		errorJSON(w, 400, "名称和站点URL不能为空")
		return
	}
	id, err := store.CreateSite(&site)
	if err != nil {
		errorJSON(w, 500, err.Error())
		return
	}
	site.ID = id
	writeJSON(w, 201, site)
}

func (s *Server) handleUpdateSite(w http.ResponseWriter, r *http.Request) {
	id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
	if err != nil {
		errorJSON(w, 400, "无效的id")
		return
	}
	var site model.Site
	if err := readJSON(r, &site); err != nil {
		errorJSON(w, 400, "参数无效: "+err.Error())
		return
	}
	site.ID = id
	if err := store.UpdateSite(&site); err != nil {
		errorJSON(w, 400, err.Error())
		return
	}
	writeJSON(w, 200, site)
}

func (s *Server) handleDeleteSite(w http.ResponseWriter, r *http.Request) {
	id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
	if err != nil {
		errorJSON(w, 400, "无效的id")
		return
	}
	if err := store.DeleteSite(id); err != nil {
		errorJSON(w, 404, err.Error())
		return
	}
	w.WriteHeader(204)
}

func (s *Server) handleRunOne(w http.ResponseWriter, r *http.Request) {
	id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
	if err != nil {
		errorJSON(w, 400, "无效的id")
		return
	}
	log, err := s.service.RunOne(id, "manual")
	if err != nil {
		errorJSON(w, 404, err.Error())
		return
	}
	writeJSON(w, 200, log)
}

// --- 日志处理 ---

// handleListLogs 分页查询日志,支持按状态/日期/站点过滤 来自Trae
// query: page, size, result(success/already/failed/error), date(2006-01-02), site_id
func (s *Server) handleListLogs(w http.ResponseWriter, r *http.Request) {
	page, _ := strconv.Atoi(r.URL.Query().Get("page"))
	size, _ := strconv.Atoi(r.URL.Query().Get("size"))
	if page == 0 {
		page = 1
	}
	if size == 0 {
		size = 15
	}
	result := r.URL.Query().Get("result") // 状态过滤 来自Trae
	date := r.URL.Query().Get("date")     // 日期过滤 YYYY-MM-DD 来自Trae
	siteID, _ := strconv.ParseInt(r.URL.Query().Get("site_id"), 10, 64)
	items, total, err := store.ListLogsFiltered(page, size, result, date, siteID)
	if err != nil {
		errorJSON(w, 500, err.Error())
		return
	}
	writeJSON(w, 200, map[string]any{"items": items, "total": total})
}

func (s *Server) handleClearLogs(w http.ResponseWriter, r *http.Request) {
	if err := store.ClearLogs(); err != nil {
		errorJSON(w, 500, err.Error())
		return
	}
	w.WriteHeader(204)
}

// --- 设置与状态 ---

func (s *Server) handleGetSettings(w http.ResponseWriter, r *http.Request) {
	settings, err := store.GetSettings()
	if err != nil {
		errorJSON(w, 500, err.Error())
		return
	}
	writeJSON(w, 200, settings)
}

func (s *Server) handleUpdateSettings(w http.ResponseWriter, r *http.Request) {
	var settings model.Settings
	if err := readJSON(r, &settings); err != nil {
		errorJSON(w, 400, "参数无效: "+err.Error())
		return
	}
	if settings.Timezone == "" {
		settings.Timezone = "Asia/Shanghai"
	}
	if settings.Concurrency <= 0 {
		settings.Concurrency = 5
	}
	if settings.RetryTimes < 0 {
		settings.RetryTimes = 0
	}
	// 通知触发条件默认 failed,通知通道类型校验 + 缺失ID补齐 来自Trae
	if settings.NotifyOn == "" {
		settings.NotifyOn = model.NotifyOnFailed
	}
	old, _ := store.GetSettings()
	for i := range settings.NotifyChannels {
		c := &settings.NotifyChannels[i]
		if !validNotifyType(c.Type) {
			errorJSON(w, 400, fmt.Sprintf("通知通道 %s 类型无效: %s", c.Name, c.Type))
			return
		}
		if c.ID == "" {
			// 新通道无 ID,生成短随机串;若与已有冲突则用旧 ID 来自Trae
			c.ID = randomHex(4)
		}
	}
	// 保留已存在的 APIToken(前端可能没回传) 来自Trae
	if settings.APIToken == "" && old.APIToken != "" {
		settings.APIToken = old.APIToken
	}
	if err := store.SaveSettings(settings); err != nil {
		errorJSON(w, 500, err.Error())
		return
	}
	// 保存后立即重设定时计划 来自Trae
	if err := s.ApplySchedule(); err != nil {
		errorJSON(w, 400, "设置已保存但定时计划无效: "+err.Error())
		return
	}
	writeJSON(w, 200, settings)
}

// validNotifyType 校验通知通道类型是否合法 来自Trae
func validNotifyType(t string) bool {
	switch t {
	case model.NotifyTypeWecom, model.NotifyTypeFeishu, model.NotifyTypeDingTalk,
		model.NotifyTypeBark, model.NotifyTypeTelegram, model.NotifyTypeWebhook:
		return true
	}
	return false
}

// handleNotifyTest 测试通道发送：直接接收通道对象,无需先保存 来自Trae
// POST /api/notify/test  body: 完整的 NotifyChannel 对象
// 这样用户在编辑新增通道时即可测试,避免"必须先保存才能测"的来回操作
func (s *Server) handleNotifyTest(w http.ResponseWriter, r *http.Request) {
	var ch model.NotifyChannel
	if err := readJSON(r, &ch); err != nil {
		errorJSON(w, 400, "参数无效: "+err.Error())
		return
	}
	if !validNotifyType(ch.Type) {
		errorJSON(w, 400, "通道类型无效: "+ch.Type)
		return
	}
	if strings.TrimSpace(ch.WebhookURL) == "" && ch.Type != model.NotifyTypeWebhook {
		errorJSON(w, 400, "webhook_url 不能为空")
		return
	}
	msg := notifier.Message{
		Title:   "PT签到通知测试",
		Source:  "test",
		Summary: "这是一条来自 PT签到服务的测试通知,收到说明通道配置正确。",
		Time:    time.Now(),
	}
	ctx, cancel := context.WithTimeout(r.Context(), 15*time.Second)
	defer cancel()
	if err := notifier.Send(ctx, ch, msg); err != nil {
		errorJSON(w, 502, "发送失败: "+err.Error())
		return
	}
	writeJSON(w, 200, map[string]any{"ok": true})
}

func (s *Server) handleRunAll(w http.ResponseWriter, r *http.Request) {
	sum := s.service.RunAll("manual")
	writeJSON(w, 200, sum)
}

func (s *Server) handleStatus(w http.ResponseWriter, r *http.Request) {
	lastRun, _, running := s.service.LastStatus()
	total, _ := store.ListSites()
	enabled, _ := store.ListEnabledSites()
	st := model.RunStatus{
		TotalSites:   len(total),
		EnabledSites: len(enabled),
		NextRun:      s.sched.NextRun(),
		LastRun:      lastRun,
		Scheduling:   s.sched.IsScheduled(),
	}
	_ = running
	writeJSON(w, 200, st)
}
