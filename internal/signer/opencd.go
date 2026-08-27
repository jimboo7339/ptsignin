// 来自Trae: OpenCD(皇后) 验证码签到器——需 OCR 服务识别6位验证码
// 参考 MoviePilot-Plugins/autosignin/sites/opencd.py 实现(取码->OCR->提交 plugin_sign-in.php)
// 与 hdsky 同样依赖 OCR 服务,复用包级 ocrCaptcha 函数
package signer

import (
	"context"
	"encoding/json"
	"net/http"
	"net/url"
	"strings"

	"ptsignin/internal/model"
)

// OpenCDSigner 皇后签到器,匹配 open.cd,依赖可配置的 OCR 服务识别验证码 来自Trae
type OpenCDSigner struct {
	client *http.Client
	ocrURL func() string // 返回 OCR 服务地址,空则跳过(避免直接依赖 store) 来自Trae
}

// NewOpenCD 构造皇后签到器,ocrURL 为获取 OCR 地址的回调 来自Trae
func NewOpenCD(client *http.Client, ocrURL func() string) *OpenCDSigner {
	return &OpenCDSigner{client: client, ocrURL: ocrURL}
}

// Match 匹配 open.cd 主机名(对齐插件 site_url="open.cd") 来自Trae
func (o *OpenCDSigner) Match(u string) bool {
	return strings.Contains(strings.ToLower(hostOf(u)), "open.cd")
}

// Signin 执行皇后签到:首页判已签 -> 取签到表单验证码 -> OCR -> POST 提交 来自Trae
func (o *OpenCDSigner) Signin(ctx context.Context, site model.Site) (model.SigninResult, string, error) {
	ua := site.UA
	if ua == "" {
		ua = model.DefaultUA
	}
	base := strings.TrimRight(strings.TrimSpace(site.URL), "/")
	if base == "" {
		base = "https://www.open.cd"
	}
	referer := base + "/"

	// 1) GET 首页,检测 Cookie 失效与已签状态(含 show-log 链接即已签,对齐插件 _repeat_text) 来自Trae
	html, _, _, err := httpGet(o.client, base, site.Cookie, ua, referer, nil)
	if err != nil {
		return model.ResultError, "皇后访问首页失败: " + err.Error(), err
	}
	if html == "" {
		return model.ResultFailed, "签到失败，请检查站点连通性", nil
	}
	if detectLoginFailed(html) {
		return model.ResultFailed, "签到失败，Cookie已失效", nil
	}
	if strings.Contains(html, "/plugin_sign-in.php?cmd=show-log") {
		return model.ResultAlready, "今日已签到", nil
	}

	// 2) GET plugin_sign-in.php 取签到表单(含验证码图片与 imagehash) 来自Trae
	signPage, _, _, err := httpGet(o.client, base+"/plugin_sign-in.php", site.Cookie, ua, referer, nil)
	if err != nil {
		return model.ResultError, "皇后访问签到页失败: " + err.Error(), err
	}
	if signPage == "" {
		return model.ResultFailed, "签到失败，请检查站点连通性", nil
	}
	// 提取 frmSignin 表单块,在其中取 img src 与 imagehash(对齐插件 xpath) 来自Trae
	// (?s) 让 . 跨行匹配表单内容
	formBlock := extractFirstGroup(signPage, `(?s)<form[^>]*id\s*=\s*["']frmSignin["'][^>]*>(.*?)</form>`)
	if formBlock == "" {
		return model.ResultFailed, "签到失败：未找到签到表单", nil
	}
	imgURL := extractFirstGroup(formBlock, `<img\s+[^>]*src\s*=\s*["']([^"']+)["']`)
	imgHash := extractInputValue(formBlock, "imagehash")
	if imgURL == "" || imgHash == "" {
		return model.ResultFailed, "签到失败：获取签到参数失败", nil
	}
	// 拼接完整验证码图片 URL(对齐插件 'https://www.open.cd/%s' % img_url) 来自Trae
	fullImgURL := base + "/" + strings.TrimPrefix(imgURL, "/")

	// 3) OCR 识别6位验证码(对齐插件:最多重试3次,要求6位) 来自Trae
	ocrURL := ""
	if o.ocrURL != nil {
		ocrURL = strings.TrimSpace(o.ocrURL())
	}
	if ocrURL == "" {
		return model.ResultFailed, "皇后需配置 OCR 服务(设置页)，已跳过", nil
	}
	code, err := ocrCaptcha(o.client, ctx, ocrURL, fullImgURL, site.Cookie, ua)
	if err != nil || len(code) != 6 {
		return model.ResultFailed, "签到失败：验证码识别失败", nil
	}

	// 4) POST plugin_sign-in.php?cmd=signin,提交 imagehash/imagestring,按 JSON state 判断 来自Trae
	form := url.Values{}
	form.Set("imagehash", imgHash)
	form.Set("imagestring", code)
	body, _, _, err := httpPostForm(o.client, base+"/plugin_sign-in.php?cmd=signin", form, site.Cookie, ua, referer, nil)
	if err != nil {
		return model.ResultError, "皇后提交签到失败: " + err.Error(), err
	}
	var r struct {
		State     string `json:"state"`
		Signdays  string `json:"signindays"`
		Integral  string `json:"integral"`
	}
	if jerr := json.Unmarshal([]byte(body), &r); jerr != nil {
		return model.ResultFailed, "皇后签到响应解析失败: " + strings.TrimSpace(body), nil
	}
	if r.State == "success" {
		return model.ResultSuccess, "签到成功", nil
	}
	return model.ResultFailed, "签到失败：" + r.State, nil
}
