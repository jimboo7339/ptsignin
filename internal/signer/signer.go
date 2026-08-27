// 来自Trae: 签到引擎包，定义签到器接口与调度引擎
package signer

import (
	"context"
	"net/http"
	"sync"
	"time"

	"ptsignin/internal/model"
)

// Signer 站点签到器接口，特殊站点可实现该接口并注册到引擎 来自Trae
type Signer interface {
	// Match 根据站点URL判断是否由本签到器处理 来自Trae
	Match(url string) bool
	// Signin 执行签到，返回结果状态与描述信息 来自Trae
	Signin(ctx context.Context, site model.Site) (model.SigninResult, string, error)
}

// Engine 签到引擎，管理内置签到器并按站点URL路由；未匹配时使用通用签到器 来自Trae
type Engine struct {
	handlers []Signer           // 特殊站点签到器，按注册顺序匹配 来自Trae
	generic  *GenericSigner     // 通用可配置签到器，作为默认兜底 来自Trae
	client   *http.Client       // 复用的HTTP客户端(带连接池) 来自Trae
	mu       sync.Mutex         // 保护并发执行的日志写入(预留) 来自Trae
}

// NewEngine 构造签到引擎实例 来自Trae
func NewEngine() *Engine {
	e := &Engine{}
	e.client = &http.Client{
		Transport: &http.Transport{
			MaxIdleConns:        20,
			MaxIdleConnsPerHost: 5,
			IdleConnTimeout:     90 * time.Second,
		},
		// 默认跟随重定向，签到页常会跳转 来自Trae
		CheckRedirect: func(req *http.Request, via []*http.Request) error {
			if len(via) >= 10 {
				return http.ErrUseLastResponse
			}
			return nil
		},
	}
	e.generic = NewGenericSigner(e.client)
	return e
}

// Register 注册特殊站点签到器，注册后优先于通用签到器匹配 来自Trae
func (e *Engine) Register(s Signer) {
	e.handlers = append(e.handlers, s)
}

// Client 暴露内部 HTTP 客户端，供特殊签到器复用(连接池/重定向策略统一) 来自Trae
func (e *Engine) Client() *http.Client {
	return e.client
}

// pick 按站点URL挑选签到器，未命中特殊签到器则返回通用签到器 来自Trae
func (e *Engine) pick(url string) Signer {
	for _, h := range e.handlers {
		if h.Match(url) {
			return h
		}
	}
	return e.generic
}

// Signin 对单个站点执行签到，自动选择对应签到器 来自Trae
func (e *Engine) Signin(ctx context.Context, site model.Site) (model.SigninResult, string, error) {
	s := e.pick(site.URL)
	return s.Signin(ctx, site)
}

// Run 并发执行多个站点的签到，concurrency 控制并发上限，retryTimes 控制失败重试次数 来自Trae
// onDone 回调在每个站点完成后调用，用于记录日志 来自Trae
func (e *Engine) Run(ctx context.Context, sites []model.Site, concurrency, retryTimes int,
	source string, onDone func(site model.Site, result model.SigninResult, msg string)) {
	if concurrency <= 0 {
		concurrency = 1
	}
	if retryTimes < 0 {
		retryTimes = 0
	}
	sem := make(chan struct{}, concurrency)
	var wg sync.WaitGroup
	for _, site := range sites {
		site := site
		select {
		case <-ctx.Done():
			return
		default:
		}
		wg.Add(1)
		sem <- struct{}{}
		go func() {
			defer wg.Done()
			defer func() { <-sem }()
			timeout := time.Duration(site.Timeout) * time.Second
			if timeout <= 0 {
				timeout = 30 * time.Second
			}
			var result model.SigninResult
			var msg string
			var err error
			// 含重试的执行循环，仅在失败或异常时重试 来自Trae
			for attempt := 0; attempt <= retryTimes; attempt++ {
				cctx, cancel := context.WithTimeout(ctx, timeout)
				result, msg, err = e.Signin(cctx, site)
				cancel()
				if err != nil {
					result = model.ResultError
					msg = "请求异常: " + err.Error()
				}
				// 成功或已签到则跳出，无需重试 来自Trae
				if result == model.ResultSuccess || result == model.ResultAlready {
					break
				}
				// 失败且仍有重试次数，短暂等待后重试 来自Trae
				if attempt < retryTimes {
					select {
					case <-ctx.Done():
						return
					case <-time.After(3 * time.Second):
					}
				}
			}
			if onDone != nil {
				onDone(site, result, msg)
			}
		}()
	}
	wg.Wait()
}
