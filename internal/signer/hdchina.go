// 来自Trae: HDChina(瓷器)签到器——GET首页提取 csrf + POST 签到接口
// 参考 MoviePilot-Plugins/autosignin/sites/hdchina.py 实现
// 流程:GET 首页(只保留 hdchina= cookie) -> 检测已签/cookie失效 -> 提取 x-csrf -> POST plugin_sign-in.php?cmd=signin body csrf=xxx -> JSON state 判断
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

// HDChinaSigner 瓷器签到器,匹配 hdchina.org 来自Trae
type HDChinaSigner struct {
	client *http.Client
}

// NewHDChina 构造瓷器签到器 来自Trae
func NewHDChina(client *http.Client) *HDChinaSigner {
	return &HDChinaSigner{client: client}
}

// Match 匹配 hdchina.org 主机名 来自Trae
func (h *HDChinaSigner) Match(u string) bool {
	return strings.Contains(strings.ToLower(hostOf(u)), "hdchina.org")
}

// Signin 执行瓷器签到 来自Trae
func (h *HDChinaSigner) Signin(ctx context.Context, site model.Site) (model.SigninResult, string, error) {
	ua := site.UA
	if ua == "" {
		ua = model.DefaultUA
	}
	base := strings.TrimRight(strings.TrimSpace(site.URL), "/")
	if base == "" {
		base = "https://hdchina.org"
	}
	referer := base + "/"

	// 1) 瓷器 cookie 特殊处理:每天签到后过期,只保留 hdchina= 部分(对齐插件逻辑) 来自Trae
	cookie := ""
	for _, sub := range strings.Split(site.Cookie, ";") {
		sub = strings.TrimSpace(sub)
		if strings.Contains(sub, "hdchina=") {
			cookie += sub + ";"
		}
	}
	if !strings.Contains(cookie, "hdchina=") {
		return model.ResultFailed, "签到失败，Cookie已失效", nil
	}

	// 2) GET 首页,检测 cookie 失效/已签,并提取 x-csrf 来自Trae
	homeURL := base + "/index.php"
	html, newCookie, _, err := httpGet(h.client, homeURL, cookie, ua, referer, nil)
	if err != nil {
		return model.ResultError, "瓷器访问首页失败: " + err.Error(), err
	}
	if html == "" {
		return model.ResultFailed, "签到失败，请检查站点连通性", nil
	}
	if detectLoginFailed(html) {
		return model.ResultFailed, "签到失败，Cookie已失效", nil
	}
	if strings.Contains(html, `已签到`) {
		return model.ResultAlready, "今日已签到", nil
	}
	csrf := extractMetaCSRF(html, "x-csrf")
	if csrf == "" {
		return model.ResultFailed, "签到失败：获取 x-csrf 失败", nil
	}

	// 3) POST 签到接口 plugin_sign-in.php?cmd=signin,带首页返回的新 cookie + csrf 来自Trae
	// 插件用首页响应的 Set-Cookie 作为签到 cookie,这里用合并后的 newCookie
	form := url.Values{}
	form.Set("csrf", csrf)
	signURL := base + "/plugin_sign-in.php?cmd=signin"
	body, _, status, err := httpPostForm(h.client, signURL, form, newCookie, ua, referer, nil)
	if err != nil {
		return model.ResultError, "瓷器签到请求失败: " + err.Error(), err
	}
	var r struct {
		State any `json:"state"`
	}
	if jerr := json.Unmarshal([]byte(body), &r); jerr != nil {
		return model.ResultFailed, fmt.Sprintf("瓷器签到响应解析失败(状态码%d)", status), nil
	}
	// state 可能是 bool(true) 或 string("success"),统一判断真值 来自Trae
	if toBool(r.State) {
		return model.ResultSuccess, "签到成功", nil
	}
	return model.ResultFailed, "签到失败：不正确的CSRF / Incorrect CSRF token", nil
}

// toBool 宽松判断 JSON 字段是否为真值(bool/string/number) 来自Trae
// 用于 hdchina state 字段(true / "success") 与 zhuque status(200) 的统一判断
func toBool(v any) bool {
	switch t := v.(type) {
	case bool:
		return t
	case string:
		s := strings.ToLower(t)
		return s == "true" || s == "success" || s == "1"
	case float64:
		return t != 0
	}
	return false
}
