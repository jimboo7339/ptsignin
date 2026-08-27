// 来自Trae: TTG(ToTheGlory)签到器——GET首页提取签名参数 + POST签到接口
// 参考 MoviePilot-Plugins/autosignin/sites/ttg.py 实现
// 流程:GET 首页(检测已签 + 正则提取 signed_timestamp/signed_token) -> POST /signed.php body signed_timestamp=xxx&signed_token=xxx -> 文本判断
package signer

import (
	"context"
	"fmt"
	"net/http"
	"net/url"
	"strings"

	"ptsignin/internal/model"
)

// TTGSigner 北邮人签到器,匹配 totheglory.im 来自Trae
type TTGSigner struct {
	client *http.Client
}

// NewTTG 构造 TTG 签到器 来自Trae
func NewTTG(client *http.Client) *TTGSigner {
	return &TTGSigner{client: client}
}

// Match 匹配 totheglory.im 主机名 来自Trae
func (t *TTGSigner) Match(u string) bool {
	return strings.Contains(strings.ToLower(hostOf(u)), "totheglory.im")
}

// Signin 执行 TTG 签到 来自Trae
func (t *TTGSigner) Signin(ctx context.Context, site model.Site) (model.SigninResult, string, error) {
	ua := site.UA
	if ua == "" {
		ua = model.DefaultUA
	}
	base := strings.TrimRight(strings.TrimSpace(site.URL), "/")
	if base == "" {
		base = "https://totheglory.im"
	}
	referer := base + "/"

	// 1) GET 首页:检测 cookie 失效 + 已签 + 提取签名参数 来自Trae
	html, _, _, err := httpGet(t.client, base, site.Cookie, ua, referer, nil)
	if err != nil {
		return model.ResultError, "TTG 访问首页失败: " + err.Error(), err
	}
	if html == "" {
		return model.ResultFailed, "签到失败，请检查站点连通性", nil
	}
	if detectLoginFailed(html) {
		return model.ResultFailed, "签到失败，Cookie已失效", nil
	}
	// 已签标志:<b style="color:green;">已签到</b> 来自Trae
	if strings.Contains(html, `已签到</b>`) {
		return model.ResultAlready, "今日已签到", nil
	}
	// 从首页 JS 提取 signed_timestamp(10位) 与 signed_token 来自Trae
	timestamp := extractFirstGroup(html, `signed_timestamp:\s*"(\d{10})"`)
	token := extractFirstGroup(html, `signed_token:\s*"([^"]+)"`)
	if timestamp == "" || token == "" {
		return model.ResultFailed, "签到失败：未提取到签名参数", nil
	}

	// 2) POST /signed.php,带签名参数 来自Trae
	form := url.Values{}
	form.Set("signed_timestamp", timestamp)
	form.Set("signed_token", token)
	signURL := base + "/signed.php"
	body, _, _, err := httpPostForm(t.client, signURL, form, site.Cookie, ua, referer, nil)
	if err != nil {
		return model.ResultError, "TTG 签到请求失败: " + err.Error(), err
	}
	if strings.Contains(body, "您已连续签到") {
		return model.ResultSuccess, "签到成功", nil
	}
	if strings.Contains(body, "亲，您今天已签到过，不要太贪哦") {
		return model.ResultAlready, "今日已签到", nil
	}
	return model.ResultFailed, fmt.Sprintf("签到失败(%s)", strings.TrimSpace(body)), nil
}
