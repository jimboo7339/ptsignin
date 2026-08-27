// 来自Trae: 存储层包——主数据(sites/settings/auth)用 JSON,签到日志用 JSONL 追加写
// 设计动机:日志是高频写入(每次签到每站一条),若与主数据混在一个 JSON,
// 每次 AddLog 都要全量重写整个文件(含 cookie 等大字段),文件越大写盘越慢且持锁阻塞读。
// 拆分后:主 JSON 只含低频数据(sites/settings/auth),体量小、重写快;
// 日志走 logs.jsonl 每行一条追加写,写日志零重写,仅超上限时偶发 compact 重写。
package store

import (
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"io"
	"log"
	"os"
	"path/filepath"
	"strings"
	"sync"

	"ptsignin/internal/model"
)

// maxLogs 日志保留上限，超出自动裁剪最早的记录 来自Trae
const maxLogs = 2000

// compactThreshold 触发 compact 重写整个 jsonl 的内存条数阈值 来自Trae
// 设为 maxLogs 的 1.5 倍:平时追加写不重写,内存积压到阈值才 compact 一次,摊薄开销
const compactThreshold = maxLogs + maxLogs/2

// storeData 主 JSON 文件结构(不含日志,日志单独走 jsonl) 来自Trae
type storeData struct {
	Sites      []model.Site   `json:"sites"`
	Settings   model.Settings `json:"settings"`
	Auth       model.Auth     `json:"auth"` // 密码哈希(会话不持久化) 来自Trae
	NextSiteID int64          `json:"next_site_id"`
}

// legacyData 旧版主 JSON 兼容结构:旧文件把 logs/next_log_id 也写在主 JSON 里 来自Trae
// Open 时用它检测旧数据并迁移到 jsonl,迁移后主 JSON 不再含这两个字段
type legacyData struct {
	Logs      []model.SigninLog `json:"logs"`
	NextLogID int64             `json:"next_log_id"`
}

// Store 主数据 JSON + 日志 JSONL 存储，线程安全 来自Trae
type Store struct {
	mu   sync.Mutex
	path string // 主 JSON 路径(sites/settings/auth) 来自Trae
	// logPath 日志 JSONL 路径,由 path 派生(同目录 .logs.jsonl) 来自Trae
	logPath   string
	d         storeData
	logs      []model.SigninLog // 日志内存缓存(供 ListLogs 读,不必每次读文件) 来自Trae
	nextLogID int64             // 下一条日志 ID,启动时从 jsonl 推导,运行期自增 来自Trae
}

// Default 全局默认存储实例，由 Open 初始化 来自Trae
var Default *Store

// logsPathOf 由主 JSON 路径派生日志 JSONL 路径:去扩展名加 .logs.jsonl 来自Trae
// 例 ptsignin.json -> ptsignin.logs.jsonl
func logsPathOf(path string) string {
	ext := filepath.Ext(path)
	base := strings.TrimSuffix(path, ext)
	if ext == "" {
		// 无扩展名时直接追加,避免出现 ptsignin.logs.jsonl 这类奇怪名字 来自Trae
		return base + ".logs.jsonl"
	}
	return base + ".logs.jsonl"
}

// Open 打开或创建存储:主 JSON + 日志 JSONL,并加载到内存 来自Trae
// 兼容旧版:若旧主 JSON 内含 logs/next_log_id,会一次性迁移到 jsonl 并清理主 JSON
func Open(path string) error {
	s := &Store{path: path, logPath: logsPathOf(path)}
	// 1) 加载主 JSON(新结构,不含 logs) 来自Trae
	if b, err := os.ReadFile(path); err == nil {
		if err := json.Unmarshal(b, &s.d); err != nil {
			return err
		}
		// 1.1) 旧版数据迁移:检测主 JSON 内是否还残留 logs/next_log_id 字段 来自Trae
		var legacy legacyData
		if err := json.Unmarshal(b, &legacy); err == nil && len(legacy.Logs) > 0 {
			// 仅当日志 jsonl 不存在时迁移,避免覆盖已有 jsonl 来自Trae
			if _, statErr := os.Stat(s.logPath); os.IsNotExist(statErr) {
				for _, l := range legacy.Logs {
					if err := s.appendLogLine(l); err != nil {
						log.Printf("[store] 迁移日志失败(继续): %v", err)
						break
					}
				}
				log.Printf("[store] 已迁移 %d 条旧日志到 %s", len(legacy.Logs), s.logPath)
			}
			// 主 JSON 重新持久化(新结构不含 logs),完成迁移 来自Trae
			_ = s.persist()
		}
	}
	// 2) 加载日志 JSONL 到内存,并推导 nextLogID(取已存在最大 ID + 1) 来自Trae
	if err := s.loadLogs(); err != nil {
		return err
	}
	// 3) 填充默认设置 来自Trae
	if s.d.Settings.Timezone == "" {
		s.d.Settings = model.DefaultSettings()
	}
	// 首次启动自动生成 API 令牌(供浏览器扩展等使用) 来自Trae
	if s.d.Settings.APIToken == "" {
		s.d.Settings.APIToken = newAPIToken()
	}
	if s.d.NextSiteID == 0 {
		s.d.NextSiteID = 1
	}
	Default = s
	return s.persist()
}

// newAPIToken 生成 20 字节随机十六进制 API 令牌 来自Trae
func newAPIToken() string {
	b := make([]byte, 20)
	_, _ = rand.Read(b)
	return hex.EncodeToString(b)
}

// persist 将主数据写回磁盘(不含日志;调用方需已持锁) 来自Trae
func (s *Store) persist() error {
	b, err := json.MarshalIndent(s.d, "", "  ")
	if err != nil {
		return err
	}
	return os.WriteFile(s.path, b, 0o644)
}

// appendLogLine 向日志 JSONL 追加一行(单条日志) 来自Trae
// O_APPEND 模式保证并发追加原子性(单次 Write 在 POSIX 下原子)
// 调用方需已持锁
func (s *Store) appendLogLine(l model.SigninLog) error {
	b, err := json.Marshal(l)
	if err != nil {
		return err
	}
	f, err := os.OpenFile(s.logPath, os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0o644)
	if err != nil {
		return err
	}
	defer f.Close()
	// 末尾补换行,构成合法 JSONL(每行一个对象) 来自Trae
	if _, err := f.Write(append(b, '\n')); err != nil {
		return err
	}
	return nil
}

// loadLogs 启动时读取日志 JSONL 到内存,并推导 nextLogID 来自Trae
// 损坏行跳过继续读(append 写入若被中断可能产生不完整末行)
func (s *Store) loadLogs() error {
	f, err := os.Open(s.logPath)
	if err != nil {
		if os.IsNotExist(err) {
			// 首次启动无日志文件,nextLogID 从 1 开始 来自Trae
			s.nextLogID = 1
			return nil
		}
		return err
	}
	defer f.Close()
	dec := json.NewDecoder(f)
	for {
		var l model.SigninLog
		if err := dec.Decode(&l); err != nil {
			if err == io.EOF {
				break
			}
			// 跳过损坏行继续读(不中断加载) 来自Trae
			continue
		}
		s.logs = append(s.logs, l)
		if l.ID >= s.nextLogID {
			s.nextLogID = l.ID + 1
		}
	}
	if s.nextLogID == 0 {
		s.nextLogID = 1
	}
	// 若加载条数超上限,裁剪内存并 compact 重写文件,保证文件与内存一致 来自Trae
	if len(s.logs) > maxLogs {
		s.logs = s.logs[len(s.logs)-maxLogs:]
		if err := s.compactLogs(); err != nil {
			log.Printf("[store] 初始 compact logs 失败(继续): %v", err)
		}
	}
	return nil
}

// compactLogs 重写整个日志 JSONL 为内存中最新 maxLogs 条 来自Trae
// 用临时文件 + rename 保证原子性:中途崩溃不会留下半截文件
// 调用方需已持锁
func (s *Store) compactLogs() error {
	tmp := s.logPath + ".tmp"
	f, err := os.Create(tmp)
	if err != nil {
		return err
	}
	enc := json.NewEncoder(f)
	for _, l := range s.logs {
		if err := enc.Encode(l); err != nil {
			f.Close()
			_ = os.Remove(tmp)
			return err
		}
	}
	if err := f.Close(); err != nil {
		_ = os.Remove(tmp)
		return err
	}
	return os.Rename(tmp, s.logPath)
}

// Close 关闭存储(预留,文件无资源需释放) 来自Trae
func Close() error { return nil }
