// 来自Trae: HDSky 验证码签到器——需 OCR 服务识别6位验证码
// 参考 MoviePilot-Plugins/autosignin/sites/hdsky.py 实现(取码->OCR->提交 showup.php)
package signer

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"time"

	"ptsignin/internal/model"
)

// HDSkySigner 天空签到器，匹配 hdsky.me，依赖可配置的 OCR 服务识别验证码 来自Trae
type HDSkySigner struct {
	client *http.Client
	ocrURL func() string // 返回 OCR 服务地址，空则跳过 来自Trae
}

// NewHDSky 构造天空签到器，ocrURL 为获取 OCR 地址的回调(避免直接依赖 store) 来自Trae
func NewHDSky(client *http.Client, ocrURL func() string) *HDSkySigner {
	return &HDSkySigner{client: client, ocrURL: ocrURL}
}

// Match 匹配 hdsky.me 主机名 来自Trae
func (h *HDSkySigner) Match(u string) bool {
	return strings.Contains(strings.ToLower(hostOf(u)), "hdsky.me")
}

// Signin 执行 HDSky 签到：先判已签到/Cookie失效，再取验证码->OCR->提交 来自Trae
func (h *HDSkySigner) Signin(ctx context.Context, site model.Site) (model.SigninResult, string, error) {
	ua := site.UA
	if ua == "" {
		ua = model.DefaultUA
	}
	base := "https://hdsky.me"
	referer := strings.TrimRight(site.URL, "/")
	if referer == "" {
		referer = base
	}

	// 1) 访问首页，判断今日是否已签到、Cookie 是否失效 来自Trae
	html, err := h.getPage(ctx, base, site.Cookie, ua, referer)
	if err != nil {
		return model.ResultError, "HDSky 访问首页失败: " + err.Error(), err
	}
	if html == "" {
		return model.ResultError, "签到失败，请检查站点连通性", nil
	}
	if strings.Contains(html, "login.php") {
		return model.ResultFailed, "签到失败，Cookie已失效", nil
	}
	if strings.Contains(html, "已签到") {
		return model.ResultAlready, "今日已签到", nil
	}

	// 2) 取验证码 imagehash(最多重试3次) 来自Trae
	imgHash, err := h.fetchImageHash(ctx, site.Cookie, ua, base)
	if err != nil || imgHash == "" {
		return model.ResultFailed, "签到失败：未获取到验证码", nil
	}

	// 3) 下载验证码图片并发给 OCR 服务(最多重试3次，要求6位结果) 来自Trae
	ocrURL := ""
	if h.ocrURL != nil {
		ocrURL = strings.TrimSpace(h.ocrURL())
	}
	if ocrURL == "" {
		return model.ResultFailed, "HDSky 需配置 OCR 服务(设置页)，已跳过", nil
	}
	imgURL := fmt.Sprintf("%s/image.php?action=regimage&imagehash=%s", base, imgHash)
	// 复用包级 ocrCaptcha(下载图片+OCR 识别),与 opencd 共用 来自Trae
	code, err := ocrCaptcha(h.client, ctx, ocrURL, imgURL, site.Cookie, ua)
	if err != nil || len(code) != 6 {
		return model.ResultFailed, "签到失败：验证码识别失败", nil
	}

	// 4) 提交签到表单到 showup.php，按 JSON 返回判定结果 来自Trae
	body := url.Values{}
	body.Set("action", "showup")
	body.Set("imagehash", imgHash)
	body.Set("imagestring", code)
	resp, err := h.postForm(ctx, base+"/showup.php", body, site.Cookie, ua, referer)
	if err != nil {
		return model.ResultError, "HDSky 提交签到失败: " + err.Error(), err
	}
	defer resp.Body.Close()
	data, _ := io.ReadAll(io.LimitReader(resp.Body, 1*1024*1024))
	var r struct {
		Success bool   `json:"success"`
		Message string `json:"message"`
	}
	if err := json.Unmarshal(data, &r); err != nil {
		return model.ResultFailed, fmt.Sprintf("HDSky 签到响应解析失败: %s", strings.TrimSpace(string(data))), nil
	}
	if r.Success {
		return model.ResultSuccess, "签到成功", nil
	}
	switch r.Message {
	case "date_unmatch":
		return model.ResultAlready, "今日已签到", nil
	case "invalid_imagehash":
		return model.ResultFailed, "签到失败：验证码错误", nil
	}
	return model.ResultFailed, "签到失败：" + r.Message, nil
}

// getPage 用 Cookie+UA GET 目标页面，返回解码后的文本 来自Trae
func (h *HDSkySigner) getPage(ctx context.Context, target, cookie, ua, referer string) (string, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, target, nil)
	if err != nil {
		return "", err
	}
	req.Header.Set("User-Agent", ua)
	req.Header.Set("Cookie", cookie)
	req.Header.Set("Referer", referer)
	req.Header.Set("Accept", "text/html,application/xhtml+xml,application/xml;q=0.9,*/*;q=0.8")
	resp, err := h.client.Do(req)
	if err != nil {
		return "", err
	}
	defer resp.Body.Close()
	data, err := io.ReadAll(io.LimitReader(resp.Body, 2*1024*1024))
	if err != nil {
		return "", err
	}
	return string(data), nil
}

// fetchImageHash POST image_code_ajax.php 取验证码 hash，带重试 来自Trae
func (h *HDSkySigner) fetchImageHash(ctx context.Context, cookie, ua, base string) (string, error) {
	for attempt := 0; attempt <= 3; attempt++ {
		form := url.Values{}
		form.Set("action", "new")
		req, err := http.NewRequestWithContext(ctx, http.MethodPost, base+"/image_code_ajax.php", strings.NewReader(form.Encode()))
		if err != nil {
			return "", err
		}
		req.Header.Set("User-Agent", ua)
		req.Header.Set("Cookie", cookie)
		req.Header.Set("Content-Type", "application/x-www-form-urlencoded; charset=UTF-8")
		req.Header.Set("Accept", "*/*")
		req.Header.Set("Referer", base+"/index.php")
		resp, err := h.client.Do(req)
		if err != nil {
			time.Sleep(time.Second)
			continue
		}
		data, _ := io.ReadAll(io.LimitReader(resp.Body, 256*1024))
		resp.Body.Close()
		var r struct {
			Success bool   `json:"success"`
			Code    string `json:"code"`
		}
		if json.Unmarshal(data, &r) == nil && r.Success && r.Code != "" {
			return r.Code, nil
		}
		time.Sleep(time.Second)
	}
	return "", nil
}

// postForm 提交表单 POST 请求(返回响应供调用方处理) 来自Trae
func (h *HDSkySigner) postForm(ctx context.Context, target string, form url.Values, cookie, ua, referer string) (*http.Response, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, target, strings.NewReader(form.Encode()))
	if err != nil {
		return nil, err
	}
	req.Header.Set("User-Agent", ua)
	req.Header.Set("Cookie", cookie)
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	req.Header.Set("Referer", referer)
	return h.client.Do(req)
}
