// 来自Trae: 数据模型定义包，定义站点、签到日志、设置等结构体
package model

import "time"

// DefaultUA 默认 User-Agent，站点未配置 UA 时使用 来自Trae
const DefaultUA = "Mozilla/5.0 (Windows NT 10.0; Win64; x64) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/124.0.0.0 Safari/537.36"

// Site 表示一个 PT 站点的签到配置，由前端页面维护 来自Trae
type Site struct {
	ID           int64     `json:"id"`
	Name         string    `json:"name"`          // 站点名称 来自Trae
	URL          string    `json:"url"`           // 站点基础URL，如 https://hdsky.me 来自Trae
	Cookie       string    `json:"cookie"`        // 站点Cookie，签到时携带 来自Trae
	UA           string    `json:"ua"`            // User-Agent，为空使用默认 来自Trae
	SigninURL    string    `json:"signin_url"`    // 签到页面或接口地址，可为相对URL 来自Trae
	SigninMethod string    `json:"signin_method"` // 请求方法 GET/POST，默认GET 来自Trae
	SigninBody   string    `json:"signin_body"`   // POST请求体，表单或JSON 来自Trae
	ContentType  string    `json:"content_type"`  // 请求体类型，如 application/x-www-form-urlencoded 来自Trae
	Token        string    `json:"token"`         // API类站点的Authorization Token，可选 来自Trae
	Headers      string    `json:"headers"`       // 额外自定义请求头，JSON格式字符串 来自Trae
	SuccessRegex string    `json:"success_regex"` // 命中表示签到成功的正则 来自Trae
	AlreadyRegex string    `json:"already_regex"` // 命中表示今日已签到的正则 来自Trae
	Enabled      bool      `json:"enabled"`       // 是否启用自动签到 来自Trae
	Timeout      int       `json:"timeout"`       // 请求超时秒数，0使用默认值 来自Trae
	Remark       string    `json:"remark"`        // 备注信息 来自Trae
	CreatedAt    time.Time `json:"created_at"`
	UpdatedAt    time.Time `json:"updated_at"`
}

// SigninResult 签到结果状态类型 来自Trae
type SigninResult string

const (
	ResultSuccess SigninResult = "success" // 签到成功 来自Trae
	ResultAlready SigninResult = "already" // 今日已签到 来自Trae
	ResultFailed  SigninResult = "failed"  // 签到失败 来自Trae
	ResultError   SigninResult = "error"   // 请求异常 来自Trae
)

// SigninLog 单次签到日志记录 来自Trae
type SigninLog struct {
	ID        int64         `json:"id"`
	SiteID    int64         `json:"site_id"`
	SiteName  string        `json:"site_name"`
	Result    SigninResult  `json:"result"`
	Success   bool          `json:"success"`    // 兼容字段：成功或已签到均为true 来自Trae
	Message   string        `json:"message"`    // 结果详情信息 来自Trae
	Source    string        `json:"source"`     // 触发来源：cron/manual 来自Trae
	CreatedAt time.Time     `json:"created_at"`
}

// Setting 应用全局设置，键值对存储 来自Trae
type Setting struct {
	Key   string `json:"key"`
	Value string `json:"value"`
}

// Auth 鉴权数据：存储密码哈希与盐(会话仅存内存，重启需重新登录) 来自Trae
// 哈希算法：sha256(salt + ":" + password)，纯标准库实现，无需 bcrypt 依赖 来自Trae
type Auth struct {
	PasswordHash string `json:"password_hash"` // salted sha256 十六进制串 来自Trae
	Salt         string `json:"salt"`         // 随机盐，十六进制串 来自Trae
}

// Settings 配置结构，供 API 读写 来自Trae
type Settings struct {
	Cron           string           `json:"cron"`            // 5位cron表达式，如 0 9 * * * 表示每天9点 来自Trae
	Timezone       string           `json:"timezone"`         // 时区，如 Asia/Shanghai 来自Trae
	Concurrency    int              `json:"concurrency"`      // 并发签到数，默认5 来自Trae
	RetryTimes     int              `json:"retry_times"`      // 失败重试次数，默认0不重试 来自Trae
	Notify         bool             `json:"notify"`            // 兼容字段：是否记录通知(预留) 来自Trae
	OCRURL         string           `json:"ocr_url"`           // OCR验证码识别服务地址，HDSky等验证码站点需要 来自Trae
	APIToken       string           `json:"api_token"`         // 供浏览器扩展等非浏览器客户端使用的访问令牌 来自Trae
	NotifyOn       string           `json:"notify_on"`         // 通知触发条件: all(每次)/failed(仅失败或异常)/never(从不) 来自Trae
	NotifyChannels []NotifyChannel  `json:"notify_channels"`   // 通知通道列表(企微/钉钉/飞书/Bark/Telegram/通用webhook) 来自Trae
}

// NotifyChannel 通知通道配置：每条对应一个外部机器人或推送服务 来自Trae
// 不同类型对字段的依赖：
//   - wecom(企微机器人): WebhookURL = 企微完整机器人Webhook
//   - feishu(飞书机器人): WebhookURL = 飞书机器人Webhook，Secret = 签名校验secret(可选)
//   - dingtalk(钉钉机器人): WebhookURL = 钉钉access后的Webhook，Secret = 加签secret(可选)
//   - bark(iOS推送): WebhookURL = Bark完整地址(含key)，如 https://api.day.app/{key}
//   - telegram: WebhookURL = Bot Token，ChatID = 目标会话ID
//   - webhook(通用): WebhookURL = 自定义POST地址，按JSON发送
type NotifyChannel struct {
	ID         string `json:"id"`          // 通道唯一ID，保存时由后端生成(短随机串) 来自Trae
	Name       string `json:"name"`        // 通道名称，如"我的企微" 来自Trae
	Type       string `json:"type"`        // 通道类型: wecom/feishu/dingtalk/bark/telegram/webhook 来自Trae
	WebhookURL string `json:"webhook_url"` // Webhook地址或Bot Token(随类型而定) 来自Trae
	Secret     string `json:"secret"`      // 钉钉加签secret / 飞书签名secret(可选) 来自Trae
	ChatID     string `json:"chat_id"`     // Telegram目标会话ID(仅telegram用) 来自Trae
	Enabled    bool   `json:"enabled"`    // 是否启用该通道 来自Trae
}

// 通知通道类型枚举(供前后端校验) 来自Trae
const (
	NotifyTypeWecom     = "wecom"     // 企业微信群机器人 来自Trae
	NotifyTypeFeishu    = "feishu"    // 飞书自定义机器人 来自Trae
	NotifyTypeDingTalk  = "dingtalk"  // 钉钉自定义机器人 来自Trae
	NotifyTypeBark      = "bark"      // Bark iOS推送 来自Trae
	NotifyTypeTelegram  = "telegram"  // Telegram Bot 来自Trae
	NotifyTypeWebhook   = "webhook"   // 通用Webhook(POST JSON) 来自Trae
)

// 通知触发条件枚举 来自Trae
const (
	NotifyOnAll    = "all"     // 每次签到后都通知 来自Trae
	NotifyOnFailed = "failed"  // 仅当存在失败或异常时通知(默认) 来自Trae
	NotifyOnNever  = "never"   // 从不通知 来自Trae
)

// DefaultSettings 默认设置值 来自Trae
func DefaultSettings() Settings {
	return Settings{
		Cron:        "0 9 * * *",
		Timezone:    "Asia/Shanghai",
		Concurrency: 5,
		RetryTimes:  0,
		Notify:      false,
		OCRURL:      "",
		NotifyOn:    NotifyOnFailed, // 默认仅失败/异常时通知 来自Trae
	}
}

// RunStatus 运行状态信息，供页面展示 来自Trae
type RunStatus struct {
	EnabledSites int       `json:"enabled_sites"` // 启用站点数 来自Trae
	TotalSites   int       `json:"total_sites"`   // 站点总数 来自Trae
	NextRun      time.Time `json:"next_run"`      // 下次执行时间，零值表示未调度 来自Trae
	LastRun      time.Time `json:"last_run"`      // 上次执行时间 来自Trae
	LastResult   string    `json:"last_result"`   // 上次执行结果摘要 来自Trae
	Scheduling   bool      `json:"scheduling"`    // 定时任务是否已启用 来自Trae
}
