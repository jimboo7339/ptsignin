// 来自Trae: TJUPT(北洋) 豆瓣验证码签到器——下载验证码图片算感知hash,调豆瓣 suggest API 取候选图,
// 比对相似度(>0.9)确定正确选项,POST 提交;签到成功后缓存 hash->答案 到本地文件复用
// 参考 MoviePilot-Plugins/autosignin/sites/tjupt.py 实现(_tohash/_comparehash/豆瓣检索/本地答案缓存)
package signer

import (
	"context"
	"encoding/json"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"time"

	"ptsignin/internal/model"
)

// TJUPTSigner 北洋签到器,匹配 tjupt.org,依赖豆瓣图片匹配算法(无外部服务依赖) 来自Trae
type TJUPTSigner struct {
	client     *http.Client
	answerFile func() string // 返回答案缓存 JSON 路径(hash->ban_robot value),空则不缓存 来自Trae
}

// NewTJUPT 构造北洋签到器,answerFile 为获取答案缓存路径的回调(避免直接依赖 store) 来自Trae
func NewTJUPT(client *http.Client, answerFile func() string) *TJUPTSigner {
	return &TJUPTSigner{client: client, answerFile: answerFile}
}

// Match 匹配 tjupt.org 主机名(对齐插件 site_url="tjupt.org") 来自Trae
func (t *TJUPTSigner) Match(u string) bool {
	return strings.Contains(strings.ToLower(hostOf(u)), "tjupt.org")
}

// Signin 执行北洋签到:取验证码->算hash->查本地答案/豆瓣匹配->POST 提交->缓存答案 来自Trae
func (t *TJUPTSigner) Signin(ctx context.Context, site model.Site) (model.SigninResult, string, error) {
	ua := site.UA
	if ua == "" {
		ua = model.DefaultUA
	}
	base := strings.TrimRight(strings.TrimSpace(site.URL), "/")
	if base == "" {
		base = "https://www.tjupt.org"
	}
	referer := base + "/"
	// 对齐插件 _sign_in_url = https://www.tjupt.org/attendance.php 来自Trae
	signinURL := base + "/attendance.php"

	// 1) GET 签到页,检测 Cookie 失效与已签状态(对齐插件 _sign_regex) 来自Trae
	html, _, _, err := httpGet(t.client, signinURL, site.Cookie, ua, referer, nil)
	if err != nil {
		return model.ResultError, "北洋签到访问失败: " + err.Error(), err
	}
	if html == "" {
		return model.ResultFailed, "签到失败，请检查站点连通性", nil
	}
	if detectLoginFailed(html) {
		return model.ResultFailed, "签到失败，Cookie已失效", nil
	}
	if strings.Contains(html, `<a href="attendance.php">今日已签到</a>`) {
		return model.ResultAlready, "今日已签到", nil
	}

	// 2) 提取验证码图片 src(//table[@class="captcha"]//img/@src,对齐插件 xpath) 来自Trae
	// (?s) 让 . 跨行匹配 table 内容
	captchaBlock := extractFirstGroup(html, `(?s)<table[^>]*class\s*=\s*["']captcha["'][^>]*>(.*?)</table>`)
	if captchaBlock == "" {
		return model.ResultFailed, "签到失败，未获取到签到图片", nil
	}
	imgSrc := extractFirstGroup(captchaBlock, `<img\s+[^>]*src\s*=\s*["']([^"']+)["']`)
	if imgSrc == "" {
		return model.ResultFailed, "签到失败，未获取到签到图片", nil
	}
	// 拼接完整图片 URL(对齐插件 "https://www.tjupt.org" + img_url) 来自Trae
	captchaImgURL := imgSrc
	if !strings.HasPrefix(imgSrc, "http") {
		captchaImgURL = base + imgSrc
	}

	// 3) 下载验证码图片并计算感知 hash(对齐插件 _tohash) 来自Trae
	captchaHash, err := downloadImageHash(t.client, captchaImgURL, site.Cookie, ua, referer)
	if err != nil || captchaHash == "" {
		return model.ResultFailed, "签到失败，签到图片处理失败", nil
	}

	// 4) 提取 ban_robot 选项(value,选项文本)(对齐插件 xpath input+following-sibling::text()) 来自Trae
	answers := extractRadioOptions(html, "ban_robot")
	if len(answers) == 0 {
		return model.ResultFailed, "签到失败，未获取到答案选项", nil
	}

	// 5) 优先查本地答案缓存(hash->value),命中则直接提交(对齐插件 exits_answers) 来自Trae
	answerValue := t.lookupLocalAnswer(captchaHash)
	if answerValue == "" {
		// 本地无答案则请求豆瓣匹配(对齐插件豆瓣检索逻辑) 来自Trae
		answerValue = t.matchByDouban(answers, captchaHash, ua)
	}
	if answerValue == "" {
		return model.ResultFailed, "签到失败，未获取到匹配答案", nil
	}

	// 6) POST 提交 ban_robot=answer & submit=提交(对齐插件 __signin) 来自Trae
	form := url.Values{}
	form.Set("ban_robot", answerValue)
	form.Set("submit", "提交")
	body, _, _, err := httpPostForm(t.client, signinURL, form, site.Cookie, ua, referer, nil)
	if err != nil {
		return model.ResultError, "北洋签到提交失败: " + err.Error(), err
	}

	// 7) 成功判断(对齐插件 _succeed_regex 三种成功文案) 来自Trae
	if matchAnyRegex(body, []string{
		`这是您的首次签到，本次签到获得\d+个魔力值。`,
		`签到成功，这是您的第\d+次签到，已连续签到\d+天，本次签到获得\d+个魔力值。`,
		`重新签到成功，本次签到获得\d+个魔力值`,
	}) {
		// 8) 签到成功写入本地答案缓存(对齐插件 __write_local_answer) 来自Trae
		t.saveLocalAnswer(captchaHash, answerValue)
		return model.ResultSuccess, "签到成功", nil
	}
	return model.ResultFailed, "签到失败，请到页面查看", nil
}

// matchByDouban 遍历选项文本,调豆瓣 suggest API 取候选图,比对相似度>0.9 即视为正确答案 来自Trae
// 对齐插件:GET https://movie.douban.com/j/subject_suggest?q={answer},取返回项 img 下载算 hash 比对
func (t *TJUPTSigner) matchByDouban(answers [][2]string, captchaHash, ua string) string {
	const doubanReferer = "https://movie.douban.com"
	for _, ans := range answers {
		value := ans[0]
		text := ans[1]
		// 豆瓣 suggest API(返回 JSON 数组,每项含 img/title) 来自Trae
		apiURL := "https://movie.douban.com/j/subject_suggest?q=" + url.QueryEscape(text)
		body, _, _, err := httpGet(t.client, apiURL, "", ua, doubanReferer, nil)
		if err != nil || body == "" {
			// 豆瓣请求失败,间隔 5s 后继续下一项(对齐插件防 ban) 来自Trae
			time.Sleep(5 * time.Second)
			continue
		}
		var results []struct {
			Img string `json:"img"`
		}
		if jerr := json.Unmarshal([]byte(body), &results); jerr != nil {
			// 兼容单对象返回:非数组则包成数组重试解析(对齐插件 isinstance 判断) 来自Trae
			var single struct {
				Img string `json:"img"`
			}
			if json.Unmarshal([]byte(body), &single) == nil {
				results = []struct {
					Img string `json:"img"`
				}{{Img: single.Img}}
			}
		}
		for _, r := range results {
			if r.Img == "" {
				continue
			}
			// 下载豆瓣候选图算 hash(带豆瓣 Referer,对齐插件) 来自Trae
			candidateHash, err := downloadImageHash(t.client, r.Img, "", ua, doubanReferer)
			if err != nil || candidateHash == "" {
				continue
			}
			score := compareHash(captchaHash, candidateHash)
			if score > 0.9 {
				return value // 相似度>0.9 视为正确答案(对齐插件) 来自Trae
			}
		}
		// 间隔 5s,防止请求太频繁被豆瓣屏蔽 ip(对齐插件) 来自Trae
		time.Sleep(5 * time.Second)
	}
	return ""
}

// lookupLocalAnswer 读取本地答案缓存文件,返回该 hash 对应的 ban_robot value,无则空串 来自Trae
func (t *TJUPTSigner) lookupLocalAnswer(hash string) string {
	path := ""
	if t.answerFile != nil {
		path = t.answerFile()
	}
	if path == "" {
		return ""
	}
	data, err := os.ReadFile(path)
	if err != nil {
		return ""
	}
	var m map[string]string
	if json.Unmarshal(data, &m) != nil {
		return ""
	}
	return m[hash]
}

// saveLocalAnswer 签到成功后将 hash->answer 追加写入本地答案缓存 JSON,供下次直接命中 来自Trae
func (t *TJUPTSigner) saveLocalAnswer(hash, answer string) {
	path := ""
	if t.answerFile != nil {
		path = t.answerFile()
	}
	if path == "" {
		return
	}
	// 先读已有缓存,合并后写回(避免覆盖其他 hash 的答案) 来自Trae
	m := map[string]string{}
	if data, err := os.ReadFile(path); err == nil {
		_ = json.Unmarshal(data, &m)
	}
	m[hash] = answer
	_ = os.MkdirAll(filepath.Dir(path), 0o755)
	if data, err := json.MarshalIndent(m, "", "    "); err == nil {
		_ = os.WriteFile(path, data, 0o644)
	}
}
