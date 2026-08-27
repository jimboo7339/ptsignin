// 来自Trae: 签到日志的插入与查询实现——追加写 JSONL + 内存缓存
// 写:AddLog 分配 ID 后 O_APPEND 追加一行到 logs.jsonl,再 append 内存;
// 超过 compactThreshold 时偶发 compact 重写整个 jsonl 为最新 maxLogs 条
// 读:直接从内存缓存返回(倒序分页),不读文件
package store

import (
	"log"
	"os"
	"time"

	"ptsignin/internal/model"
)

// AddLog 写入一条签到日志:追加一行到 JSONL + 更新内存缓存,必要时 compact 来自Trae
// 文件追加失败不抛 panic,仅返回 error(调用方已忽略错误以保证签到主流程不被日志拖垮)
func AddLog(l *model.SigninLog) error {
	s := Default
	s.mu.Lock()
	defer s.mu.Unlock()
	l.ID = s.nextLogID
	if l.ID == 0 {
		l.ID = 1
	}
	s.nextLogID++
	if l.CreatedAt.IsZero() {
		l.CreatedAt = time.Now()
	}
	// 1) 先追加写文件,失败则不进内存(避免内存与文件不一致) 来自Trae
	if err := s.appendLogLine(*l); err != nil {
		log.Printf("[store] append log 失败: %v", err)
		return err
	}
	// 2) 再 append 内存缓存 来自Trae
	s.logs = append(s.logs, *l)
	// 3) 内存积压到阈值才 compact 重写整个 jsonl,摊薄写盘开销 来自Trae
	if len(s.logs) > compactThreshold {
		// 裁剪内存到最新 maxLogs 条,再重写文件保持一致 来自Trae
		s.logs = s.logs[len(s.logs)-maxLogs:]
		if err := s.compactLogs(); err != nil {
			// compact 失败不影响已追加的数据,仅记日志,下次再试 来自Trae
			log.Printf("[store] compact logs 失败(继续): %v", err)
		}
	}
	return nil
}

// ListLogs 分页查询日志，按时间倒序 来自Trae
// page 从1开始，size 为每页条数；返回日志列表与总数
// 直接读内存缓存,不读文件(内存与文件经 AddLog/compact 保持一致)
func ListLogs(page, size int) ([]model.SigninLog, int, error) {
	return ListLogsFiltered(page, size, "", "", 0)
}

// ListLogsFiltered 分页查询日志(支持按状态/日期/站点过滤) 来自Trae
// result: ""=全部, "success"/"already"/"failed"/"error"
// date: ""=全部, "2006-01-02" 格式
// siteID: 0=全部
func ListLogsFiltered(page, size int, result, date string, siteID int64) ([]model.SigninLog, int, error) {
	if page < 1 {
		page = 1
	}
	if size <= 0 {
		size = 20
	}
	s := Default
	s.mu.Lock()
	defer s.mu.Unlock()
	// 先过滤再倒序,避免全量反转 来自Trae
	var filtered []model.SigninLog
	for _, v := range s.logs {
		// 状态过滤 来自Trae
		if result != "" && string(v.Result) != result {
			continue
		}
		// 日期过滤(按 YYYY-MM-DD 匹配 CreatedAt) 来自Trae
		if date != "" && v.CreatedAt.Format("2006-01-02") != date {
			continue
		}
		// 站点过滤 来自Trae
		if siteID > 0 && v.SiteID != siteID {
			continue
		}
		filtered = append(filtered, v)
	}
	total := len(filtered)
	if total == 0 {
		return []model.SigninLog{}, 0, nil
	}
	// 构造倒序切片(最新在前) 来自Trae
	reversed := make([]model.SigninLog, total)
	for i, v := range filtered {
		reversed[total-1-i] = v
	}
	start := (page - 1) * size
	if start >= total {
		return []model.SigninLog{}, total, nil
	}
	end := start + size
	if end > total {
		end = total
	}
	out := make([]model.SigninLog, end-start)
	copy(out, reversed[start:end])
	return out, total, nil
}

// ClearLogs 清空全部日志:清空 JSONL 文件 + 清空内存 + 重置 nextLogID 来自Trae
func ClearLogs() error {
	s := Default
	s.mu.Lock()
	defer s.mu.Unlock()
	s.logs = nil
	s.nextLogID = 1
	// os.WriteFile 写空内容等价于截断为 0 字节,文件不存在则创建空文件 来自Trae
	return os.WriteFile(s.logPath, nil, 0o644)
}
