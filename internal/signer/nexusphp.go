// 来自Trae: NexusPHP 通用配置签到器——用内置规则表覆盖流程简单的站点
// 覆盖站点(基于 MoviePilot autosignin 插件源码归纳):
//   - pttime(GET /attendance.php + 字符串判断)
//   - hdcity(GET /sign + 字符串判断)
//   - hdarea(POST /sign_in.php body action=sign_in)
//   - nexushd(POST /signin.php body action=post&content=)
//   - pterclub(GET /attendance-ajax.php + JSON status 判断)
//   - hares(GET /attendance.php?action=sign + JSON code 判断)
// 这些站点流程同质(单接口请求 + 结果判断),用配置表驱动避免 6 个重复文件
package signer

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/url"
	"strings"

	"ptsignin/internal/model"
)

// nexusRule 单站点签到规则配置 来自Trae
type nexusRule struct {
	domain         string   // 匹配域名(主机名子串匹配),如 pttime.org
	signinPath     string   // 签到接口路径(相对,如 /attendance.php) 来自Trae
	method         string   // GET/POST
	postBody       string   // POST body(form-encoded 字符串),如 action=sign_in 来自Trae
	successMatch   []string // 响应含任一关键词即成功(与 JSON 判断二选一) 来自Trae
	alreadyMatch   []string // 响应含任一关键词即已签
	jsonKey        string   // JSON 判断:取该字段字符串值
	jsonSuccessVal string   // JSON:字段==此值则成功
	jsonAlreadyVal string   // JSON:字段==此值则已签;空串表示"非成功值即已签" 来自Trae
	acceptJSON     bool     // 请求头是否加 Accept: application/json(hares 需要) 来自Trae
}

// nexusRules 内置 NexusPHP 站点规则表,按域名匹配 来自Trae
// 流程参照插件 sites/*.py 实现
var nexusRules = []nexusRule{
	{
		domain:       "pttime.org",
		signinPath:   "/attendance.php",
		method:       "GET",
		successMatch: []string{"签到成功"},
	},
	{
		domain:       "hdcity.city",
		signinPath:   "/sign",
		method:       "GET",
		successMatch: []string{"本次签到获得魅力"},
		alreadyMatch: []string{"已签到"},
	},
	{
		domain:       "hdarea.club",
		signinPath:   "/sign_in.php",
		method:       "POST",
		postBody:     "action=sign_in",
		successMatch: []string{"此次签到您获得"},
		alreadyMatch: []string{"请不要重复签到哦"},
	},
	{
		domain:       "nexushd.org",
		signinPath:   "/signin.php",
		method:       "POST",
		postBody:     "action=post&content=",
		successMatch: []string{"本次签到获得"},
		alreadyMatch: []string{"你今天已经签到过了"},
	},
	{
		domain:         "pterclub.com",
		signinPath:     "/attendance-ajax.php",
		method:         "GET",
		jsonKey:        "status",
		jsonSuccessVal: "1",
		jsonAlreadyVal: "0",
	},
	{
		domain:         "hares.top",
		signinPath:     "/attendance.php?action=sign",
		method:         "GET",
		jsonKey:        "code",
		jsonSuccessVal: "0",
		jsonAlreadyVal: "", // 非成功值(code!=0)即已签,如 code=1 "您今天已经签到过了" 来自Trae
		acceptJSON:     true,
	},
}

// NexusPHPSigner 配置驱动的 NexusPHP 通用签到器,按域名匹配规则表执行签到 来自Trae
type NexusPHPSigner struct {
	client *http.Client
}

// NewNexusPHP 构造 NexusPHP 通用签到器 来自Trae
func NewNexusPHP(client *http.Client) *NexusPHPSigner {
	return &NexusPHPSigner{client: client}
}

// Match 命中规则表中任一域名即由本签到器处理 来自Trae
func (n *NexusPHPSigner) Match(u string) bool {
	host := strings.ToLower(hostOf(u))
	for _, r := range nexusRules {
		if strings.Contains(host, r.domain) {
			return true
		}
	}
	return false
}

// ruleFor 取命中规则(首个匹配),无则返回 nil 来自Trae
func ruleFor(u string) *nexusRule {
	host := strings.ToLower(hostOf(u))
	for i := range nexusRules {
		if strings.Contains(host, nexusRules[i].domain) {
			return &nexusRules[i]
		}
	}
	return nil
}

// Signin 按命中规则执行签到 来自Trae
func (n *NexusPHPSigner) Signin(ctx context.Context, site model.Site) (model.SigninResult, string, error) {
	rule := ruleFor(site.URL)
	if rule == nil {
		// 理论上不会进入(Match 已过滤),防御性返回 来自Trae
		return model.ResultError, "无匹配 NexusPHP 规则", nil
	}
	ua := site.UA
	if ua == "" {
		ua = model.DefaultUA
	}
	// 构造签到 URL:优先用站点配置 URL 的 scheme+host,空则用 https://{域名} 来自Trae
	base := strings.TrimRight(strings.TrimSpace(site.URL), "/")
	if base == "" {
		base = "https://" + rule.domain
	}
	target := base + rule.signinPath
	referer := base + "/"

	var body string
	var cookie2 = site.Cookie
	var status int
	var err error
	extra := map[string]string{}
	if rule.acceptJSON {
		extra["Accept"] = "application/json"
	}
	if strings.EqualFold(rule.method, "POST") {
		// POST 表单签到(hdarea/nexushd) 来自Trae
		form, perr := url.ParseQuery(rule.postBody)
		if perr != nil {
			return model.ResultError, "解析 POST body 失败: " + perr.Error(), perr
		}
		_, cookie2, status, err = httpPostForm(n.client, target, form, site.Cookie, ua, referer, extra)
	} else {
		var respBody string
		respBody, cookie2, status, err = httpGet(n.client, target, site.Cookie, ua, referer, extra)
		body = respBody
	}
	if err != nil {
		return model.ResultError, fmt.Sprintf("签到请求失败: %v", err), err
	}
	_ = cookie2
	if body == "" {
		return model.ResultFailed, "签到失败，请检查站点连通性", nil
	}
	if detectLoginFailed(body) {
		return model.ResultFailed, "签到失败，Cookie已失效", nil
	}

	// JSON 判断(pterclub/hares) 来自Trae
	if rule.jsonKey != "" && rule.jsonSuccessVal != "" {
		var m map[string]any
		if jerr := json.Unmarshal([]byte(body), &m); jerr != nil {
			// 响应非 JSON,退化为字符串判断(部分站已签返回非 JSON 文本) 来自Trae
			if containsAny(body, rule.alreadyMatch) {
				return model.ResultAlready, "今日已签到", nil
			}
			return model.ResultFailed, fmt.Sprintf("签到响应解析失败(状态码%d)", status), nil
		}
		val := fmt.Sprintf("%v", m[rule.jsonKey])
		if val == rule.jsonSuccessVal {
			return model.ResultSuccess, "签到成功", nil
		}
		if rule.jsonAlreadyVal != "" {
			if val == rule.jsonAlreadyVal {
				return model.ResultAlready, "今日已签到", nil
			}
			// 既非成功也非已签值,视为失败,返回原始 message 供排查 来自Trae
			if msg, ok := m["msg"].(string); ok && msg != "" {
				return model.ResultFailed, "签到失败: " + msg, nil
			}
			return model.ResultFailed, fmt.Sprintf("签到失败(code=%s)", val), nil
		}
		// jsonAlreadyVal 为空:非成功值即视为已签(hares 模式) 来自Trae
		return model.ResultAlready, "今日已签到", nil
	}

	// 字符串判断(pttime/hdcity/hdarea/nexushd) 来自Trae
	if containsAny(body, rule.alreadyMatch) {
		return model.ResultAlready, "今日已签到", nil
	}
	if containsAny(body, rule.successMatch) {
		return model.ResultSuccess, "签到成功", nil
	}
	return model.ResultFailed, fmt.Sprintf("签到失败(状态码%d，未命中成功标志)", status), nil
}
