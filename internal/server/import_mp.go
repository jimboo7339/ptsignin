// 来自Trae: 从 MoviePilot site 表导入站点的接口(按主机名 upsert，保留签到专用配置)
package server

import (
	"encoding/json"
	"io"
	"net/http"
	"strconv"
	"strings"

	"ptsignin/internal/store"
)

// mpSite 对应 MoviePilot site 表的一行，字段宽松以容忍 MP 的多种类型(number/string/bool) 来自Trae
// MP 表的 rss/filter/render/public/downloader 等无关列会被 json.Unmarshal 自动忽略 来自Trae
type mpSite struct {
	Name     string `json:"name"`
	Domain   string `json:"domain"`
	URL      string `json:"url"`
	Cookie   string `json:"cookie"`
	UA       string `json:"ua"`
	Token    string `json:"token"`
	APIKey   string `json:"apikey"`
	Timeout  any    `json:"timeout"`   // bigint，PG导出可能为 number 或 string 来自Trae
	IsActive any    `json:"is_active"` // boolean，可能为 bool/string("true")/0/1 来自Trae
}

// importMPReq 包裹形式的请求体(也接受顶层数组) 来自Trae
type importMPReq struct {
	Items []mpSite `json:"items"`
}

// importMPResult 导入结果汇总 来自Trae
type importMPResult struct {
	Imported int      `json:"imported"` // 成功处理条数(新建+更新) 来自Trae
	Created   int      `json:"created"`
	Updated   int      `json:"updated"`
	Skipped   int      `json:"skipped"` // 无可用域名的行被跳过 来自Trae
	Details   []string `json:"details"`
}

// toInt 宽松地把 any 转成 int，兼容 number/string/float 来自主键bigint导出 来自Trae
func toInt(v any) int {
	switch t := v.(type) {
	case float64:
		return int(t)
	case int:
		return t
	case string:
		n, _ := strconv.Atoi(strings.TrimSpace(t))
		return n
	case bool:
		if t {
			return 1
		}
		return 0
	}
	return 0
}

// toBool 宽松地把 any 转成 bool，兼容 bool/string("true")/0/1 来自Trae
func toBool(v any) bool {
	switch t := v.(type) {
	case bool:
		return t
	case string:
		s := strings.ToLower(strings.TrimSpace(t))
		return s == "true" || s == "1" || s == "t" || s == "yes"
	case float64:
		return t != 0
	case int:
		return t != 0
	}
	return false
}

// handleImportMP 接收 MoviePilot site 表导出的 JSON(数组或 {items:[...]})，按主机名 upsert 来自Trae
func (s *Server) handleImportMP(w http.ResponseWriter, r *http.Request) {
	body, err := io.ReadAll(io.LimitReader(r.Body, 4*1024*1024))
	if err != nil {
		errorJSON(w, 400, "读取请求体失败: "+err.Error())
		return
	}
	defer r.Body.Close()

	var items []mpSite
	trimmed := strings.TrimSpace(string(body))
	if trimmed == "" {
		errorJSON(w, 400, "请求体为空")
		return
	}
	// 顶层是数组则直接解析，否则按 {items:[...]} 解析 来自Trae
	if trimmed[0] == '[' {
		if err := json.Unmarshal(body, &items); err != nil {
			errorJSON(w, 400, "JSON解析失败(数组): "+err.Error())
			return
		}
	} else {
		var req importMPReq
		// 不禁止未知字段，MP 多余列会被忽略 来自Trae
		if err := json.Unmarshal(body, &req); err != nil {
			errorJSON(w, 400, "JSON解析失败: "+err.Error())
			return
		}
		items = req.Items
	}

	res := importMPResult{Details: []string{}}
	for _, it := range items {
		// 主机名优先用 url 计算，其次用 domain 列 来自Trae
		host := hostOf(it.URL)
		if host == "" {
			host = strings.TrimSpace(it.Domain)
		}
		if host == "" {
			res.Skipped++
			res.Details = append(res.Details, "跳过(无域名): "+it.Name)
			continue
		}
		// url 为空但有 domain 时，拼成 https://domain 作为站点URL 来自Trae
		siteURL := it.URL
		if siteURL == "" && it.Domain != "" {
			siteURL = "https://" + it.Domain
		}
		// token 优先取 token 列，其次 apikey 列(部分站点用apikey) 来自Trae
		token := it.Token
		if token == "" {
			token = it.APIKey
		}
		timeout := toInt(it.Timeout)
		enabled := toBool(it.IsActive)

		id, created, err := store.UpsertSiteByHost(host, it.Name, siteURL, it.Cookie, it.UA, token, timeout, enabled)
		if err != nil {
			res.Skipped++
			res.Details = append(res.Details, "失败: "+it.Name+" ("+err.Error()+")")
			continue
		}
		res.Imported++
		if created {
			res.Created++
			res.Details = append(res.Details, "新建: "+it.Name)
		} else {
			res.Updated++
			res.Details = append(res.Details, "更新: "+it.Name)
		}
		_ = id
	}
	writeJSON(w, 200, res)
}
