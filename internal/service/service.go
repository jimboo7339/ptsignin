// 来自Trae: 服务编排层，串联签到引擎与存储，提供单站与批量签到并记录日志
package service

import (
	"context"
	"fmt"
	"log"
	"sync"
	"time"

	"ptsignin/internal/model"
	"ptsignin/internal/notifier"
	"ptsignin/internal/signer"
	"ptsignin/internal/store"
)

// Summary 一次批量签到的汇总结果 来自Trae
type Summary struct {
	Total     int                  `json:"total"`      // 参与站点总数 来自Trae
	Success   int                  `json:"success"`    // 签到成功数 来自Trae
	Already   int                  `json:"already"`    // 今日已签到数 来自Trae
	Failed    int                  `json:"failed"`     // 签到失败数 来自Trae
	Error     int                  `json:"error"`      // 请求异常数 来自Trae
	StartedAt time.Time            `json:"started_at"` // 开始时间 来自Trae
	Duration  time.Duration        `json:"duration"`   // 耗时(纳秒) 来自Trae
	Details   []model.SigninLog    `json:"details"`    // 各站点结果 来自Trae
}

// Service 签到服务，封装批量签到与单站签到的执行流程 来自Trae
type Service struct {
	engine *signer.Engine
	mu     sync.Mutex
	now    time.Time       // 上次执行时间 来自Trae
	result string          // 上次执行结果摘要 来自Trae
	running bool           // 是否正在执行批量签到 来自Trae
}

// New 构造服务实例，注入签到引擎 来自Trae
func New(engine *signer.Engine) *Service {
	return &Service{engine: engine}
}

// RunAll 执行全部已启用站点的签到 来自Trae
// source 为触发来源：cron(定时) 或 manual(手动)
func (s *Service) RunAll(source string) Summary {
	s.mu.Lock()
	if s.running {
		// 已有任务在跑，直接返回空汇总，避免重叠 来自Trae
		s.mu.Unlock()
		return Summary{StartedAt: s.now}
	}
	s.running = true
	s.mu.Unlock()
	defer func() {
		s.mu.Lock()
		s.running = false
		s.mu.Unlock()
	}()

	settings, _ := store.GetSettings()
	sites, err := store.ListEnabledSites()
	sum := Summary{StartedAt: time.Now()}
	if err != nil {
		s.recordStatus(sum.StartedAt, "加载站点失败: "+err.Error())
		return sum
	}
	sum.Total = len(sites)
	if len(sites) == 0 {
		s.recordStatus(sum.StartedAt, "无已启用站点")
		return sum
	}

	var mu sync.Mutex
	onDone := func(site model.Site, result model.SigninResult, msg string) {
		success := result == model.ResultSuccess || result == model.ResultAlready
		log := model.SigninLog{
			SiteID:    site.ID,
			SiteName:  site.Name,
			Result:    result,
			Success:   success,
			Message:   msg,
			Source:    source,
			CreatedAt: time.Now(),
		}
		_ = store.AddLog(&log)
		mu.Lock()
		defer mu.Unlock()
		sum.Details = append(sum.Details, log)
		switch result {
		case model.ResultSuccess:
			sum.Success++
		case model.ResultAlready:
			sum.Already++
		case model.ResultFailed:
			sum.Failed++
		case model.ResultError:
			sum.Error++
		}
	}

	ctx := context.Background()
	s.engine.Run(ctx, sites, settings.Concurrency, settings.RetryTimes, source, onDone)
	sum.Duration = time.Since(sum.StartedAt)
	summary := fmt.Sprintf("共%d站: 成功%d 已签到%d 失败%d 异常%d 耗时%s",
		sum.Total, sum.Success, sum.Already, sum.Failed, sum.Error, sum.Duration.Round(time.Second))
	s.recordStatus(sum.StartedAt, summary)
	// 批量签到结束后按设置触发通知(异步执行,不阻塞返回) 来自Trae
	s.maybeNotify(settings, sum, source, summary)
	return sum
}

// maybeNotify 根据设置中的 NotifyOn 与通道列表,异步推送签到结果通知 来自Trae
// 触发条件：all(每次)/failed(仅失败或异常)/never(从不)
// 通知内容：汇总 + 失败/异常站点明细
func (s *Service) maybeNotify(settings model.Settings, sum Summary, source, summary string) {
	mode := settings.NotifyOn
	if mode == "" {
		mode = model.NotifyOnFailed
	}
	if mode == model.NotifyOnNever {
		return
	}
	if mode == model.NotifyOnFailed && sum.Failed == 0 && sum.Error == 0 {
		// 没有失败/异常,且策略是只在失败时通知,则跳过 来自Trae
		return
	}
	if len(settings.NotifyChannels) == 0 {
		return
	}
	// 组装失败/异常站点明细 + 全部站点结果列表 来自Trae
	var failed []notifier.FailedSite
	var allSites []notifier.SiteResult
	for _, d := range sum.Details {
		// 组装全站点结果(逐站列出,用于通知正文) 来自Trae
		status := d.Message
		switch d.Result {
		case model.ResultSuccess:
			if status == "" || status == "模拟登录成功" {
				status = "签到成功"
			}
		case model.ResultAlready:
			if status == "" {
				status = "今日已签到"
			}
		case model.ResultFailed:
			if status == "" {
				status = "签到失败"
			}
		case model.ResultError:
			if status == "" {
				status = "请求异常"
			}
		}
		allSites = append(allSites, notifier.SiteResult{
			Name:   d.SiteName,
			Status: status,
		})
		// 失败/异常站点明细(兼容字段) 来自Trae
		if d.Result == model.ResultSuccess || d.Result == model.ResultAlready {
			continue
		}
		failed = append(failed, notifier.FailedSite{
			Name:    d.SiteName,
			Result:  string(d.Result),
			Message: d.Message,
		})
	}
	nextCount := sum.Failed + sum.Error // 下次签到数量=需重试的站点数 来自Trae
	msg := notifier.Message{
		Title:       "站点自动签到",
		Source:      source,
		Summary:     summary,
		Total:       sum.Total,
		Success:     sum.Success + sum.Already,
		Failed:      sum.Failed,
		Error:       sum.Error,
		NextCount:   nextCount,
		AllSites:    allSites,
		FailedSites: failed,
		Time:        sum.StartedAt,
	}
	// 异步发送:每通道独立 goroutine,任一通道失败只记日志不影响其他通道 来自Trae
	for _, ch := range settings.NotifyChannels {
		if !ch.Enabled {
			continue
		}
		go func(c model.NotifyChannel) {
			ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
			defer cancel()
			if err := notifier.Send(ctx, c, msg); err != nil {
				log.Printf("[notify] 通道 %s(%s) 发送失败: %v", c.Name, c.Type, err)
			}
		}(ch)
	}
}

// RunOne 执行单个站点的签到并返回日志 来自Trae
func (s *Service) RunOne(siteID int64, source string) (model.SigninLog, error) {
	site, err := store.GetSite(siteID)
	if err != nil {
		return model.SigninLog{}, fmt.Errorf("站点不存在: %w", err)
	}
	timeout := time.Duration(site.Timeout) * time.Second
	if timeout <= 0 {
		timeout = 30 * time.Second
	}
	ctx, cancel := context.WithTimeout(context.Background(), timeout)
	defer cancel()

	result, msg, err := s.engine.Signin(ctx, *site)
	if err != nil {
		result = model.ResultError
		msg = "请求异常: " + err.Error()
	}
	success := result == model.ResultSuccess || result == model.ResultAlready
	log := model.SigninLog{
		SiteID:    site.ID,
		SiteName:  site.Name,
		Result:    result,
		Success:   success,
		Message:   msg,
		Source:    source,
		CreatedAt: time.Now(),
	}
	_ = store.AddLog(&log)
	return log, nil
}

// recordStatus 记录最近一次执行状态(内存) 来自Trae
func (s *Service) recordStatus(start time.Time, result string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.now = start
	s.result = result
}

// LastStatus 返回最近一次执行的时间与摘要，以及是否正在执行 来自Trae
func (s *Service) LastStatus() (time.Time, string, bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.now, s.result, s.running
}
