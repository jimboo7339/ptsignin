// 来自Trae: 答题类签到器——52pt / chdbits，GET /bakatest.php 提取题目与选项后随机提交
// 参考 MoviePilot-Plugins/autosignin/sites/{52pt,chdbits}.py 实现
// 两站流程完全同质(bakatest.php 答题页 + 随机选 choice[] + POST 提交),合并到一个签到器
// 说明:插件支持 openai key 调 chatgpt 取答案;本实现为轻量化,仅做随机(对齐插件无 key 时的默认行为)
package signer

import (
	"context"
	"math/rand"
	"net/http"
	"net/url"
	"regexp"
	"strings"

	"ptsignin/internal/model"
)

// AnswerSigner 答题类签到器,匹配 52pt.site / ptchdbits.co 来自Trae
type AnswerSigner struct {
	client *http.Client
}

// NewAnswer 构造答题签到器,复用引擎 HTTP 客户端 来自Trae
func NewAnswer(client *http.Client) *AnswerSigner {
	return &AnswerSigner{client: client}
}

// Match 匹配 52pt.site 或 ptchdbits.co 主机名(对齐插件 site_url) 来自Trae
func (a *AnswerSigner) Match(u string) bool {
	host := strings.ToLower(hostOf(u))
	return strings.Contains(host, "52pt.site") || strings.Contains(host, "ptchdbits.co")
}

// Signin 执行答题签到:GET 题目页 -> 提取 questionid/choice[] -> 随机选 -> POST 提交 -> 判断结果 来自Trae
func (a *AnswerSigner) Signin(ctx context.Context, site model.Site) (model.SigninResult, string, error) {
	ua := site.UA
	if ua == "" {
		ua = model.DefaultUA
	}
	base := strings.TrimRight(strings.TrimSpace(site.URL), "/")
	if base == "" {
		// 无配置 URL 时按域名拼站点首页(对齐插件硬编码 https://52pt.site 等) 来自Trae
		base = "https://" + registeredDomain(hostOf(site.URL))
	}
	// 两站签到页均为 /bakatest.php(对齐插件) 来自Trae
	signinURL := base + "/bakatest.php"
	referer := base + "/"

	// 1) GET 题目页,检测 Cookie 失效与已签状态 来自Trae
	html, _, _, err := httpGet(a.client, signinURL, site.Cookie, ua, referer, nil)
	if err != nil {
		return model.ResultError, "答题签到访问失败: " + err.Error(), err
	}
	if html == "" {
		return model.ResultFailed, "签到失败，请检查站点连通性", nil
	}
	if detectLoginFailed(html) {
		return model.ResultFailed, "签到失败，Cookie已失效", nil
	}
	// 已签:含"今天已经签过到了"(对齐插件 _sign_regex) 来自Trae
	if strings.Contains(html, "今天已经签过到了") {
		return model.ResultAlready, "今日已签到", nil
	}

	// 2) 提取 questionid(隐藏字段) 与 choice[](选项,可能多个) 来自Trae
	questionid := extractInputValue(html, "questionid")
	if questionid == "" {
		return model.ResultFailed, "签到失败：未获取到题目ID", nil
	}
	choices := extractAllInputValues(html, "choice[]")
	if len(choices) == 0 {
		return model.ResultFailed, "签到失败：未获取到选项", nil
	}

	// 3) 随机选一个选项(对齐插件:无 openai key 时 random.randint) 来自Trae
	pick := choices[rand.Intn(len(choices))]

	// 4) POST 提交:questionid / choice[] / usercomment / wantskip(对齐插件 __signin) 来自Trae
	form := url.Values{}
	form.Set("questionid", questionid)
	form.Set("choice[]", pick)
	form.Set("usercomment", "太难了！")
	form.Set("wantskip", "不会")
	body, _, _, err := httpPostForm(a.client, signinURL, form, site.Cookie, ua, referer, nil)
	if err != nil {
		return model.ResultError, "答题签到提交失败: " + err.Error(), err
	}

	// 5) 结果判断:成功含"\d+点魔力值";已签含"今天已经签过到了"(对齐插件) 来自Trae
	if ok, _ := regexp.MatchString(`\d+点魔力值`, body); ok {
		return model.ResultSuccess, "签到成功", nil
	}
	if strings.Contains(body, "今天已经签过到了") {
		return model.ResultAlready, "今日已签到", nil
	}
	return model.ResultFailed, "签到失败，请到页面查看", nil
}
