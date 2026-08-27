// 来自Trae: 图片感知 hash (aHash) 与 radio 选项提取辅助——tjupt 豆瓣验证码签到专用
// 不引入外部图像库,使用 Go 标准库 image 实现解码/缩放/灰度,对齐 MP sites/tjupt.py 的 _tohash/_comparehash 算法
package signer

import (
	"bytes"
	"image"
	_ "image/jpeg" // 注册 JPEG 解码器,供 image.Decode 使用 来自Trae
	_ "image/png"  // 注册 PNG 解码器,供 image.Decode 使用 来自Trae
	"io"
	"net/http"
	"regexp"
	"strings"
)

// ahash 计算图片的感知 hash(10x10 灰度,均值二值化) 来自Trae
// 对齐 MP Tjupt._tohash:resize 到 (10,10) -> 转灰度 -> 计算平均灰度 -> 每像素 >avg 为 1 否则 0
// 使用近邻采样(PIL resize 默认行为),100 位 01 串
func ahash(img image.Image) string {
	const w, h = 10, 10
	bounds := img.Bounds()
	srcW := bounds.Dx()
	srcH := bounds.Dy()
	if srcW <= 0 || srcH <= 0 {
		return ""
	}
	grays := make([]uint8, w*h)
	var sum int
	for i := 0; i < h; i++ { // i=height(行),对齐插件 range(shape[1]) 来自Trae
		for j := 0; j < w; j++ { // j=width(列),对齐插件 range(shape[0]) 来自Trae
			// 近邻采样:源坐标 = 目标坐标 * 源尺寸 / 目标尺寸 来自Trae
			sx := bounds.Min.X + j*srcW/w
			sy := bounds.Min.Y + i*srcH/h
			r, g, b, _ := img.At(sx, sy).RGBA()
			// RGBA() 返回 16 位预乘,右移 8 位转 8 位;按 ITU-R BT.601 计算灰度 来自Trae
			gray := uint8((299*(r>>8) + 587*(g>>8) + 114*(b>>8)) / 1000)
			grays[i*w+j] = gray
			sum += int(gray)
		}
	}
	avg := float64(sum) / float64(w*h) // 浮点均值,对齐插件 Python3 浮点除法 来自Trae
	var sb strings.Builder
	for _, v := range grays {
		if float64(v) > avg {
			sb.WriteByte('1')
		} else {
			sb.WriteByte('0')
		}
	}
	return sb.String()
}

// compareHash 比较两个 hash 的相似度,返回相同位占比(0~1) 来自Trae
// 对齐 MP Tjupt._comparehash:逐位比较,相同位数 / 总位数
func compareHash(h1, h2 string) float64 {
	if len(h1) != len(h2) || len(h1) == 0 {
		return -1
	}
	n := 0
	for i := 0; i < len(h1); i++ {
		if h1[i] == h2[i] {
			n++
		}
	}
	return float64(n) / float64(len(h1))
}

// downloadImageHash 下载图片并计算感知 hash,供 tjupt 比对验证码与豆瓣候选图 来自Trae
// referer 为空时不设置 Referer(豆瓣候选图需带 https://movie.douban.com 的 Referer)
func downloadImageHash(client *http.Client, imgURL, cookie, ua, referer string) (string, error) {
	req, err := http.NewRequest(http.MethodGet, imgURL, nil)
	if err != nil {
		return "", err
	}
	req.Header.Set("User-Agent", ua)
	if cookie != "" {
		req.Header.Set("Cookie", cookie)
	}
	if referer != "" {
		req.Header.Set("Referer", referer)
	}
	req.Header.Set("Accept", "image/avif,image/webp,image/apng,image/*,*/*;q=0.8")
	resp, err := client.Do(req)
	if err != nil {
		return "", err
	}
	defer resp.Body.Close()
	data, err := io.ReadAll(io.LimitReader(resp.Body, 4*1024*1024))
	if err != nil {
		return "", err
	}
	img, _, err := image.Decode(bytes.NewReader(data))
	if err != nil {
		return "", err
	}
	return ahash(img), nil
}

// extractRadioOptions 提取 <input name="ban_robot" value="X">后紧跟的选项文本,返回 (value,text) 列表,保持文档顺序 来自Trae
// 对齐 MP xpath: //input[@name='ban_robot']/@value + //input[@name='ban_robot']/following-sibling::text()
// 用正则定位每个 input 标签,再取该标签结束位置到下一个 < 之间的文本作为选项名
func extractRadioOptions(html, name string) [][2]string {
	pattern := `<input\s+[^>]*name\s*=\s*["']` + regexp.QuoteMeta(name) + `["'][^>]*>`
	re := regexp.MustCompile(pattern)
	matches := re.FindAllStringIndex(html, -1)
	out := make([][2]string, 0, len(matches))
	for _, idx := range matches {
		tagEnd := idx[1]                          // 标签 > 之后的位置 来自Trae
		value := extractAttr(html[idx[0]:tagEnd], "value")
		rest := html[tagEnd:]
		// 选项文本:从标签后到下一个 < 或换行,去空白 来自Trae
		end := strings.IndexAny(rest, "<\n")
		var text string
		if end >= 0 {
			text = strings.TrimSpace(rest[:end])
		} else {
			text = strings.TrimSpace(rest)
		}
		if value != "" && text != "" {
			out = append(out, [2]string{value, text})
		}
	}
	return out
}
