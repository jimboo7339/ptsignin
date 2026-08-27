// 来自Trae: PT站点自动签到服务启动入口
package main

import (
	"flag"
	"fmt"
	"log"
	"os"
	"os/signal"
	"path/filepath"
	"syscall"

	"ptsignin/internal/scheduler"
	"ptsignin/internal/server"
	"ptsignin/internal/service"
	"ptsignin/internal/signer"
	"ptsignin/internal/store"
)

func main() {
	addr := flag.String("addr", ":8080", "HTTP 监听地址")                              // 来自Trae
	dataDir := flag.String("data", "./data", "数据目录(存放SQLite数据库)")               // 来自Trae
	flag.Parse()

	// 确保数据目录存在 来自Trae
	if err := os.MkdirAll(*dataDir, 0o755); err != nil {
		log.Fatalf("创建数据目录失败: %v", err)
	}
	dbPath := filepath.Join(*dataDir, "ptsignin.json")
	if err := store.Open(dbPath); err != nil {
		log.Fatalf("初始化存储失败: %v", err)
	}
	defer store.Close()
	log.Printf("存储已就绪: %s", dbPath)

	// 构建签到引擎、服务、调度器、HTTP服务 来自Trae
	engine := signer.NewEngine()
	// 注册专用签到器(对齐 MP autosignin/sites 目录,签到地址均由签到器内部硬编码,不走站点首页) 来自Trae
	// 通用 NexusPHP 站点(pttime/hdcity/hdarea/nexushd/pterclub/hares)
	engine.Register(signer.NewNexusPHP(engine.Client()))
	// csrf/参数类(hdchina/ttg/zhuque/rousipro)
	engine.Register(signer.NewHDChina(engine.Client()))
	engine.Register(signer.NewTTG(engine.Client()))
	engine.Register(signer.NewZhuque(engine.Client()))
	engine.Register(signer.NewRousiPro(engine.Client()))
	// 特殊 GET 类(btschool/hdupt/haidan/yemapt)
	engine.Register(signer.NewBTSchool(engine.Client()))
	engine.Register(signer.NewHDUpt(engine.Client()))
	engine.Register(signer.NewHaiDan(engine.Client()))
	engine.Register(signer.NewYemaPT(engine.Client()))
	// 答题类(52pt/chdbits 随机) + u2 随机
	engine.Register(signer.NewAnswer(engine.Client()))
	engine.Register(signer.NewU2(engine.Client()))
	// API/Token 类(m-team 模拟登录)
	engine.Register(signer.NewMTorrent(engine.Client()))
	// 验证码+OCR 类(HDSky/OpenCD),OCR 服务地址从设置项注入,两站共用 来自Trae
	ocrURLFn := func() string {
		st, _ := store.GetSettings()
		return st.OCRURL
	}
	engine.Register(signer.NewHDSky(engine.Client(), ocrURLFn))
	engine.Register(signer.NewOpenCD(engine.Client(), ocrURLFn))
	// 豆瓣图片匹配(tjupt),答案缓存 JSON 路径(hash->ban_robot value) 来自Trae
	answerPath := filepath.Join(*dataDir, "tjupt_answers.json")
	engine.Register(signer.NewTJUPT(engine.Client(), func() string { return answerPath }))
	svc := service.New(engine)
	sched := scheduler.New()
	srv := server.New(engine, svc, sched)

	// 信号监听，优雅退出 来自Trae
	sigCh := make(chan os.Signal, 1)
	signal.Notify(sigCh, syscall.SIGINT, syscall.SIGTERM)
	go func() {
		<-sigCh
		log.Println("收到退出信号，正在关闭服务…")
		sched.Stop()
		store.Close()
		os.Exit(0)
	}()

	fmt.Printf("PT签到服务已启动: http://localhost%s\n", addrOrDefault(*addr))
	log.Printf("监听 %s", *addr)
	if err := srv.Start(*addr); err != nil {
		log.Fatalf("服务退出: %v", err)
	}
}

// addrOrDefault 把 ":8080" 转为可点击的显示地址 来自Trae
func addrOrDefault(addr string) string {
	if addr == "" {
		return ":8080"
	}
	return addr
}
