// 来自Trae: 通知模块——支持企微/钉钉/飞书/Bark/Telegram/通用Webhook 多通道推送
// 设计：纯标准库实现，所有通道共用一个 Send 入口，按 channel.Type 分发
package notifier

import (
	"bytes"
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"time"

	"ptsignin/internal/model"
)

// FailedSite 失败/异常站点的明细，用于在通知中列出 来自Trae
type FailedSite struct {
	Name    string `json:"name"`
	Result  string `json:"result"`
	Message string `json:"message"`
}

// SiteResult 单个站点的签到结果(用于通知中逐站列出) 来自Trae
type SiteResult struct {
	Name    string // 站点名称 来自Trae
	Status  string // 结果描述: 签到成功/今日已签到/签到失败/请求异常 等 来自Trae
}

// Message 通知消息体，由 service 在签到结束后组装传入 来自Trae
type Message struct {
	Title       string       // 通知标题，默认"PT签到报告" 来自Trae
	Source      string       // 触发来源：cron/manual 来自Trae
	Summary     string       // 一行汇总，如"共10站: 成功7 已签到1 失败1 异常1 耗时12s" 来自Trae
	Total       int          // 站点总数(全部签到数量) 来自Trae
	Success     int          // 成功数(含已签到,本次签到数量) 来自Trae
	Failed      int          // 失败数 来自Trae
	Error       int          // 异常数 来自Trae
	NextCount   int          // 下次签到数量(失败+异常,需重试的站点) 来自Trae
	AllSites    []SiteResult // 全部站点签到结果(逐站列出) 来自Trae
	FailedSites []FailedSite // 失败/异常站点明细(兼容字段) 来自Trae
	Time        time.Time    // 签到开始时间 来自Trae
}

// Send 按通道类型分发发送，所有通道失败均返回 error(不抛 panic) 来自Trae
// 调用方应在 goroutine 中调用以免阻塞签到主流程
func Send(ctx context.Context, ch model.NotifyChannel, msg Message) error {
	if !ch.Enabled {
		return fmt.Errorf("通道 %s 已禁用", ch.Name)
	}
	if strings.TrimSpace(ch.WebhookURL) == "" && ch.Type != model.NotifyTypeWebhook {
		return fmt.Errorf("通道 %s 的 webhook_url 未配置", ch.Name)
	}
	// HTTP 客户端带超时，避免单通道卡死整个通知流程 来自Trae
	client := &http.Client{Timeout: 10 * time.Second}
	switch ch.Type {
	case model.NotifyTypeWecom:
		return sendWecom(ctx, client, ch, msg)
	case model.NotifyTypeFeishu:
		return sendFeishu(ctx, client, ch, msg)
	case model.NotifyTypeDingTalk:
		return sendDingTalk(ctx, client, ch, msg)
	case model.NotifyTypeBark:
		return sendBark(ctx, client, ch, msg)
	case model.NotifyTypeTelegram:
		return sendTelegram(ctx, client, ch, msg)
	case model.NotifyTypeWebhook:
		return sendWebhook(ctx, client, ch, msg)
	default:
		return fmt.Errorf("未知通知通道类型: %s", ch.Type)
	}
}

// plainText 纯文本格式消息(所有通道统一用此格式) 来自Trae
// 格式对齐用户模板:标题+三行统计+逐站结果
func (m Message) plainText() string {
	var b strings.Builder
	fmt.Fprintf(&b, "【%s】\n", m.title())
	fmt.Fprintf(&b, "全部签到数量: %d\n", m.Total)
	fmt.Fprintf(&b, "本次签到数量: %d\n", m.Success)
	fmt.Fprintf(&b, "下次签到数量: %d\n", m.NextCount)
	for _, s := range m.AllSites {
		fmt.Fprintf(&b, "【%s】%s\n", s.Name, s.Status)
	}
	return b.String()
}

// markdownText 已弃用:所有通道统一用纯文本,保留函数签名避免编译错误 来自Trae
func (m Message) markdownText() string {
	return m.plainText()
}

func (m Message) title() string {
	if m.Title == "" {
		return "PT签到报告"
	}
	return m.Title
}

// postJSON 通用 POST JSON 辅助 来自Trae
func postJSON(ctx context.Context, client *http.Client, url string, body any) error {
	b, err := json.Marshal(body)
	if err != nil {
		return err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, url, bytes.NewReader(b))
	if err != nil {
		return err
	}
	req.Header.Set("Content-Type", "application/json; charset=utf-8")
	resp, err := client.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	if resp.StatusCode >= 300 {
		t, _ := io.ReadAll(resp.Body)
		return fmt.Errorf("http %d: %s", resp.StatusCode, string(t))
	}
	return nil
}

// --- 企业微信机器人 ---
// 文档: https://developer.work.weixin.qq.com/document/path/91770
// 限制: 每个 webhook 20条/分钟,用 text 纯文本(对齐用户要求:不发卡片) 来自Trae
func sendWecom(ctx context.Context, client *http.Client, ch model.NotifyChannel, msg Message) error {
	body := map[string]any{
		"msgtype": "text",
		"text":    map[string]string{"content": msg.plainText()},
	}
	return postJSON(ctx, client, ch.WebhookURL, body)
}

// --- 飞书自定义机器人 ---
// 文档: https://open.feishu.cn/document/client-docs/bot-v3/add-custom-bot
// 启用签名校验时,需在 body 中加 timestamp(ms) 与 sign 字段 来自Trae
func sendFeishu(ctx context.Context, client *http.Client, ch model.NotifyChannel, msg Message) error {
	body := map[string]any{
		"msg_type": "text",
		"content":  map[string]string{"text": msg.plainText()},
	}
	if strings.TrimSpace(ch.Secret) != "" {
		ts := time.Now().Unix()
		sign := feishuSign(ts, ch.Secret)
		body["timestamp"] = fmt.Sprintf("%d", ts)
		body["sign"] = sign
	}
	return postJSON(ctx, client, ch.WebhookURL, body)
}

// feishuSign 飞书机器人签名: sign = base64(hmac_sha256(key=timestamp+"\n"+secret, msg="")) 来自Trae
func feishuSign(timestamp int64, secret string) string {
	stringToSign := fmt.Sprintf("%d\n%s", timestamp, secret)
	h := hmac.New(sha256.New, []byte(stringToSign))
	return base64.StdEncoding.EncodeToString(h.Sum(nil))
}

// --- 钉钉自定义机器人 ---
// 文档: https://open.dingtalk.com/document/robots/custom-robot-access
// 加签模式: URL 追加 &timestamp=&sign= ,sign = base64(hmac_sha256(key=secret, msg=timestamp+"\n"+secret)) 来自Trae
func sendDingTalk(ctx context.Context, client *http.Client, ch model.NotifyChannel, msg Message) error {
	u := ch.WebhookURL
	if strings.TrimSpace(ch.Secret) != "" {
		ts := time.Now().UnixMilli()
		stringToSign := fmt.Sprintf("%d\n%s", ts, ch.Secret)
		h := hmac.New(sha256.New, []byte(ch.Secret))
		h.Write([]byte(stringToSign))
		sign := base64.StdEncoding.EncodeToString(h.Sum(nil))
		// 钉钉机器人的 webhook 已含 access_token 参数,这里追加签名参数 来自Trae
		sep := "&"
		if !strings.Contains(u, "?") {
			sep = "?"
		}
		u = fmt.Sprintf("%s%stimestamp=%d&sign=%s", u, sep, ts, url.QueryEscape(sign))
	}
	body := map[string]any{
		"msgtype": "text",
		"text": map[string]string{
			"content": msg.plainText(),
		},
	}
	return postJSON(ctx, client, u, body)
}

// --- Bark iOS 推送 ---
// 文档: https://bark.day.app/
// 直接 GET/POST {server}/{key}/{title}/{body} 或 POST JSON {"title":...,"body":...,"group":...}
// 这里用 POST JSON 形式,WebhookURL 应为 https://api.day.app/{key} 或自建服务地址 来自Trae
func sendBark(ctx context.Context, client *http.Client, ch model.NotifyChannel, msg Message) error {
	u := strings.TrimRight(ch.WebhookURL, "/")
	// 若以 /push 结尾或就是裸地址,直接 POST JSON 到该地址; 否则按 {url}/{title}/{body} 路径拼接回退 来自Trae
	body := map[string]string{
		"title": msg.title(),
		"body":  msg.plainText(),
		"group": "ptsignin",
	}
	if strings.HasSuffix(u, "/push") || (!strings.Contains(ch.WebhookURL, "/") && false) {
		return postJSON(ctx, client, u, body)
	}
	// 回退: 兼容旧式 {server}/{key} 路径,直接 JSON POST 来自Trae
	return postJSON(ctx, client, u, body)
}

// --- Telegram Bot ---
// 文档: https://core.telegram.org/bots/api#sendmessage
// WebhookURL 填 Bot Token,ChatID 填目标会话ID(数字或 @channelname) 来自Trae
func sendTelegram(ctx context.Context, client *http.Client, ch model.NotifyChannel, msg Message) error {
	if strings.TrimSpace(ch.ChatID) == "" {
		return fmt.Errorf("telegram 通道 %s 缺少 chat_id", ch.Name)
	}
	apiURL := fmt.Sprintf("https://api.telegram.org/bot%s/sendMessage", strings.TrimSpace(ch.WebhookURL))
	body := map[string]any{
		"chat_id": ch.ChatID,
		"text":    msg.plainText(),
	}
	return postJSON(ctx, client, apiURL, body)
}

// --- 通用 Webhook ---
// 按约定 POST JSON {"title":..., "summary":..., "time":..., "details":[...]} 到自定义地址 来自Trae
// 便于接入自建通知中转服务或 ntfy/Server酱 等自定义转发 来自Trae
func sendWebhook(ctx context.Context, client *http.Client, ch model.NotifyChannel, msg Message) error {
	body := map[string]any{
		"title":   msg.title(),
		"source":  msg.Source,
		"summary": msg.Summary,
		"total":   msg.Total,
		"success": msg.Success,
		"failed":  msg.Failed,
		"error":   msg.Error,
		"time":    msg.Time.Format(time.RFC3339),
		"failed_sites": msg.FailedSites,
	}
	return postJSON(ctx, client, ch.WebhookURL, body)
}
