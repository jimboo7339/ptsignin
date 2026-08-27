// 来自Trae: 定时调度器，基于自实现cron与标准库，支持运行时重设计划与时区
package scheduler

import (
	"context"
	"sync"
	"sync/atomic"
	"time"

	"ptsignin/internal/cron"
)

// Scheduler 定时调度器，管理单条签到任务的执行计划 来自Trae
type Scheduler struct {
	mu      sync.Mutex
	spec    *cron.Spec      // 当前cron计划，nil表示未配置/暂停 来自Trae
	loc     *time.Location  // 当前时区 来自Trae
	job     func()           // 定时触发的任务 来自Trae
	running atomic.Bool      // 任务是否正在执行 来自Trae
	cancel  context.CancelFunc // 用于停止当前调度循环 来自Trae
}

// New 创建调度器，尚未启动 来自Trae
func New() *Scheduler {
	return &Scheduler{}
}

// Reschedule 按给定 cron 表达式与时区重建调度计划 来自Trae
// cronExpr 为空表示暂停调度；timezone 为 IANA 时区名
func (s *Scheduler) Reschedule(cronExpr, timezone string, job func()) error {
	s.mu.Lock()
	defer s.mu.Unlock()

	// 停止既有调度循环 来自Trae
	if s.cancel != nil {
		s.cancel()
		s.cancel = nil
	}
	loc, err := time.LoadLocation(timezone)
	if err != nil || loc == nil {
		loc = time.Local
	}
	s.loc = loc
	s.job = job

	if cronExpr == "" {
		// 暂停调度 来自Trae
		s.spec = nil
		return nil
	}
	spec, err := cron.Parse(cronExpr)
	if err != nil {
		s.spec = nil
		return err
	}
	s.spec = spec

	// 启动调度循环 来自Trae
	ctx, cancel := context.WithCancel(context.Background())
	s.cancel = cancel
	go s.loop(ctx)
	return nil
}

// loop 调度主循环：每30秒对齐到当前分钟检查是否匹配 来自Trae
func (s *Scheduler) loop(ctx context.Context) {
	ticker := time.NewTicker(30 * time.Second)
	defer ticker.Stop()
	var lastMinute time.Time
	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
		}
		s.mu.Lock()
		spec := s.spec
		loc := s.loc
		job := s.job
		s.mu.Unlock()
		if spec == nil || job == nil {
			continue
		}
		now := time.Now().In(loc).Truncate(time.Minute)
		// 同一分钟内只检查一次，避免重复执行 来自Trae
		if !lastMinute.IsZero() && now.Equal(lastMinute) {
			continue
		}
		lastMinute = now
		if !spec.Match(now) {
			continue
		}
		// 防止任务重叠执行 来自Trae
		if s.running.Swap(true) {
			continue
		}
		go func() {
			defer s.running.Store(false)
			job()
		}()
	}
}

// NextRun 返回下次执行时间，未调度时返回零值 来自Trae
func (s *Scheduler) NextRun() time.Time {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.spec == nil {
		return time.Time{}
	}
	return s.spec.Next(time.Now().In(s.loc))
}

// IsScheduled 是否已配置定时任务 来自Trae
func (s *Scheduler) IsScheduled() bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.spec != nil
}

// IsRunning 当前任务是否正在执行 来自Trae
func (s *Scheduler) IsRunning() bool {
	return s.running.Load()
}

// Stop 停止调度器 来自Trae
func (s *Scheduler) Stop() {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.cancel != nil {
		s.cancel()
		s.cancel = nil
	}
}
