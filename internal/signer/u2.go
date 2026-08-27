// 来自Trae: U2 签到器——随机选择一个 submit 按钮提交,GET showup.php 提取 req/hash/form 参数
// 参考 MoviePilot-Plugins/autosignin/sites/u2.py 实现
package signer

import (
	"context"
	"math/rand"
	"net/http"
	"net/url"
	"strings"
	"time"

	"ptsignin/internal/model"
)

// U2Signer u2 签到器,匹配 u2.dmhy.org 来自Trae
type U2Signer struct {
	client *http.Client
}

// NewU2 构造 u2 签到器,复用引擎 HTTP 客户端 来自Trae
func NewU2(client *http.Client) *U2Signer {
	return &U2Signer{client: client}
}

// Match 匹配 u2.dmhy.org 主机名(对齐插件 site_url="u2.dmhy.org") 来自Trae
func (u *U2Signer) Match(s string) bool {
	return strings.Contains(strings.ToLower(hostOf(s)), "u2.dmhy.org")
}

// Signin 执行 u2 签到:9 点前不签 -> GET showup.php 取参数 -> 随机选 submit -> POST -> 判断结果 来自Trae
func (u *U2Signer) Signin(ctx context.Context, site model.Site) (model.SigninResult, string, error) {
	ua := site.UA
	if ua == "" {
		ua = model.DefaultUA
	}
	base := strings.TrimRight(strings.TrimSpace(site.URL), "/")
	if base == "" {
		base = "https://u2.dmhy.org"
	}
	// 对齐插件:9 点前不签到(站点当日题未刷新) 来自Trae
	if time.Now().Hour() < 9 {
		return model.ResultFailed, "签到失败，9点前不签到", nil
	}
	showupURL := base + "/showup.php"
	referer := base + "/"

	// 1) GET showup.php,检测 Cookie 失效与已签状态 来自Trae
	html, _, _, err := httpGet(u.client, showupURL, site.Cookie, ua, referer, nil)
	if err != nil {
		return model.ResultError, "u2 签到访问失败: " + err.Error(), err
	}
	if html == "" {
		return model.ResultFailed, "签到失败，请检查站点连通性", nil
	}
	if detectLoginFailed(html) {
		return model.ResultFailed, "签到失败，Cookie已失效", nil
	}
	// 已签:多语言"已签到"链接(对齐插件 _sign_regex) 来自Trae
	if containsAny(html, []string{
		`<a href="showup.php">已签到</a>`,
		`<a href="showup.php">Show Up</a>`,
		`<a href="showup.php">Показать</a>`,
		`<a href="showup.php">已簽到</a>`,
	}) {
		return model.ResultAlready, "今日已签到", nil
	}

	// 2) 提取 req/hash/form 三个隐藏字段(对齐插件 xpath) 来自Trae
	reqVal := extractInputValue(html, "req")
	hashVal := extractInputValue(html, "hash")
	formVal := extractInputValue(html, "form")
	if reqVal == "" || hashVal == "" || formVal == "" {
		return model.ResultFailed, "签到失败：未获取到相关签到参数", nil
	}
	// 3) 提取所有 submit 按钮(name,value),随机选一个(对齐插件 random.randint(0,3)) 来自Trae
	buttons := extractSubmitButtons(html)
	if len(buttons) == 0 {
		return model.ResultFailed, "签到失败：未获取到提交按钮", nil
	}
	btn := buttons[rand.Intn(len(buttons))]

	// 4) POST showup.php?action=show,带 req/hash/form/message + 随机 submit 按钮 来自Trae
	form := url.Values{}
	form.Set("req", reqVal)
	form.Set("hash", hashVal)
	form.Set("form", formVal)
	form.Set("message", "一切随缘~")
	form.Set(btn[0], btn[1]) // 动态 key=submit 的 name,value=submit 的 value 来自Trae
	body, _, _, err := httpPostForm(u.client, base+"/showup.php?action=show", form, site.Cookie, ua, referer, nil)
	if err != nil {
		return model.ResultError, "u2 签到提交失败: " + err.Error(), err
	}

	// 5) 成功判断:响应含重定向脚本(对齐插件 _success_text) 来自Trae
	if strings.Contains(body, `window.location.href = 'showup.php';</script>`) {
		return model.ResultSuccess, "签到成功", nil
	}
	return model.ResultFailed, "签到失败，未知原因", nil
}
