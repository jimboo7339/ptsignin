// 来自Trae: 验证码 OCR 识别辅助——下载验证码图片并 POST 给外部 OCR 服务，返回识别文本
// hdsky/opencd 等依赖验证码的签到器复用本函数，OCR 服务地址由调用方从设置项注入
package signer

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"net/http"
	"strings"
	"time"
)

// ocrCaptcha 下载验证码图片并 POST 给 OCR 服务，返回识别文本 来自Trae
// OCR 服务约定：接收图片二进制(POST body，Content-Type: application/octet-stream)，返回 JSON {"text":"abc123"} 或纯文本
// imgURL 为验证码图片地址(需 Cookie 才能取图，故带 cookie/ua)，最多重试 3 次
func ocrCaptcha(client *http.Client, ctx context.Context, ocrURL, imgURL, cookie, ua string) (string, error) {
	imgReq, err := http.NewRequestWithContext(ctx, http.MethodGet, imgURL, nil)
	if err != nil {
		return "", err
	}
	imgReq.Header.Set("User-Agent", ua)
	if cookie != "" {
		imgReq.Header.Set("Cookie", cookie)
	}
	imgResp, err := client.Do(imgReq)
	if err != nil {
		return "", err
	}
	imgData, _ := io.ReadAll(io.LimitReader(imgResp.Body, 1*1024*1024))
	imgResp.Body.Close()

	for attempt := 0; attempt <= 3; attempt++ {
		ocrReq, err := http.NewRequestWithContext(ctx, http.MethodPost, ocrURL, bytes.NewReader(imgData))
		if err != nil {
			return "", err
		}
		ocrReq.Header.Set("Content-Type", "application/octet-stream")
		ocrReq.Header.Set("Accept", "application/json, text/plain, */*")
		ocrResp, err := client.Do(ocrReq)
		if err != nil {
			time.Sleep(time.Second)
			continue
		}
		body, _ := io.ReadAll(io.LimitReader(ocrResp.Body, 64*1024))
		ocrResp.Body.Close()
		text := parseOCRText(body)
		if text != "" {
			return text, nil
		}
		time.Sleep(time.Second)
	}
	return "", nil
}

// parseOCRText 解析 OCR 响应：优先 JSON {"text":...}，否则取纯文本去空白 来自Trae
func parseOCRText(b []byte) string {
	var r struct {
		Text string `json:"text"`
	}
	if json.Unmarshal(b, &r) == nil && r.Text != "" {
		return strings.TrimSpace(r.Text)
	}
	return strings.TrimSpace(string(b))
}
