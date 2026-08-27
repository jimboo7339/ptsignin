# PT签到 (ptsignin)

轻量级 PT 站点自动签到服务，Go 标准库实现，零外部依赖。参考 [MoviePilot-Plugins/autosignin](https://github.com/jxxghp/MoviePilot-Plugins/tree/main/plugins.v2/autosignin) 的签到逻辑，用 Go 重写并整合为独立服务。

## 功能特性

- **21 个专用签到器** — 覆盖常见 PT 站点，签到地址和正则全部硬编码在代码中，无需手动配置
- **通用签到器** — 未匹配专用签到器的站点自动尝试 `/attendance.php`，404 则回退模拟登录访问首页
- **签到结果识别** — 正则捕获签到页面文字（获得魔力值/金元宝/水晶、连续签到天数等）
- **卡片式 UI** — 暗色/亮色主题切换，站点图标自动获取，响应式卡片网格布局
- **浏览器扩展** — 一键读取浏览器已登录 PT 站 Cookie 并批量回填到服务
- **MP 数据导入** — 复用 MoviePilot 站点数据表，POST JSON 即可导入
- **定时任务** — Cron 表达式配置签到时间，支持手动一键签到
- **通知推送** — 企微/飞书/钉钉/Bark/Telegram/通用 Webhook，纯文本格式
- **日志系统** — JSONL 格式存储，支持按状态/日期/站点过滤，内存缓存 + 自动压缩
- **密码认证** — 首次访问设置密码，或通过环境变量预设密码，会话过期重新登录
- **API 令牌** — 供浏览器扩展等非页面客户端使用

## 快速开始

### Docker 部署（推荐）

```bash
# 1. 创建 docker-compose.yml (见下方配置)
# 2. 启动
docker compose up -d
# 3. 访问
open http://localhost:8080
```

### 源码构建

```bash
# 编译
go build -o ptsignin .

# 运行
./ptsignin -addr :8080 -data ./data
```

### Windows 运行

```cmd
ptsignin.exe -addr :8080 -data F:\ptsignin\data
```

## Docker Compose 配置

```yaml
services:
  ptsignin:
    # 拉取镜像部署(替换 YOUR_USERNAME)
    image: ghcr.io/jimboo7339/ptsignin:latest
    # 或源码构建:取消注释下行
    # build: .
    container_name: ptsignin
    restart: unless-stopped
    ports:
      - "8080:8080"
    environment:
      - PTSIGNIN_PASSWORD=changeme  # 访问密码,注释掉则首次页面设置
      - TZ=Asia/Shanghai
    volumes:
      - ./data:/data
    command: ["-addr", ":8080", "-data", "/data"]
```

## 环境变量

| 变量 | 说明 | 默认值 |
|------|------|--------|
| `PTSIGNIN_PASSWORD` | 访问密码，设置后以环境变量为准，页面无法改密 | 空（首次页面设置） |
| `TZ` | 时区，影响定时任务执行时间 | `Asia/Shanghai` |

## 命令行参数

| 参数 | 说明 | 默认值 |
|------|------|--------|
| `-addr` | HTTP 监听地址 | `:8080` |
| `-data` | 数据目录（存放 JSON 数据和日志） | `./data` |

## 使用流程

1. **启动服务** — 首次访问设置密码，或通过 `PTSIGNIN_PASSWORD` 环境变量预设
2. **导入站点** — 两种方式：
   - **MP 导入**：从 MoviePilot 导出站点 JSON，通过设置页导入
   - **浏览器扩展**：安装 `extension/` 目录的 Chrome 扩展，一键回填 Cookie
3. **配置签到时间** — 设置页填写 Cron 表达式（如 `0 9 * * *` 表示每天 9 点）
4. **配置通知**（可选） — 设置页添加通知通道，签到完成后推送结果
5. **一键签到** — 站点管理页点击"立即全部签到"手动触发

## 支持的专用签到器

| 签到器 | 覆盖站点 | 签到方式 |
|--------|---------|---------|
| NexusPHP | pttime/hdcity/hdarea/nexushd/pterclub/hares | 通用 NexusPHP 流程 |
| Answer | 52pt/chdbits | 答题类随机签到 |
| U2 | u2 | 随机签到 |
| MTeam | m-team | API + Token |
| HDSky | hdsky | 验证码 + OCR |
| OpenCD | opencd | 验证码 + OCR |
| TJUPT | tjupt | 豆瓣图片感知哈希匹配 |
| HDChina | hdchina | CSRF 表单提交 |
| TTG | ttg | 专用流程 |
| Zhuque | zhuque | CSRF 参数 |
| RousiPro | rousi.pro | 专用流程 |
| BTSchool | btschool | 特殊 GET |
| HDUpt | hdupt | 特殊 GET |
| HaiDan | haidan | 特殊 GET |
| YemaPT | yemapt | 特殊 GET |

## 通知格式

纯文本格式，示例：

```
【站点自动签到】
全部签到数量: 21
本次签到数量: 18
下次签到数量: 3
【财神】签到成功
【PT时间】签到成功
...
【AFUN】签到失败，状态码：404！
【我的PT】签到失败，Cookie已失效！
```

## 数据存储

| 文件 | 内容 | 格式 |
|------|------|------|
| `ptsignin.json` | 站点/设置/鉴权数据 | JSON |
| `ptsignin.logs.jsonl` | 签到日志（每行一条） | JSONL |
| `tjupt_answers.json` | TJUPT 验证码答案缓存 | JSON |

日志内存缓存达 3000 条时自动压缩至 2000 条，避免文件无限增长。

## API 接口

| 方法 | 路径 | 说明 |
|------|------|------|
| `POST` | `/api/auth/setup` | 首次设置密码 |
| `POST` | `/api/auth/login` | 登录 |
| `GET` | `/api/sites` | 获取站点列表 |
| `POST` | `/api/sites` | 新增站点 |
| `PUT` | `/api/sites/{id}` | 更新站点 |
| `DELETE` | `/api/sites/{id}` | 删除站点 |
| `POST` | `/api/sites/{id}/run` | 手动触发单站签到 |
| `POST` | `/api/run` | 手动触发全部签到 |
| `POST` | `/api/sites/import-mp` | 导入 MP 站点数据 |
| `POST` | `/api/cookies/import` | 浏览器扩展回填 Cookie |
| `GET` | `/api/logs` | 获取日志（支持过滤） |
| `GET/PUT` | `/api/settings` | 读取/更新设置 |
| `GET` | `/api/status` | 运行状态 |
| `POST` | `/api/notify/test` | 测试通知通道 |

## 浏览器扩展

`extension/` 目录包含 Chrome 扩展，加载方式：
1. 打开 `chrome://extensions`
2. 开启"开发者模式"
3. "加载已解压的扩展程序"，选择 `extension/` 目录
4. 点击扩展图标，输入服务地址和 API 令牌
5. 一键导入已登录 PT 站 Cookie

## 技术栈

- **Go 1.22** — 纯标准库实现，零外部依赖
- **embed** — 前端静态资源嵌入二进制
- **JSON/JSONL** — 轻量数据存储，无数据库依赖

## License

MIT
