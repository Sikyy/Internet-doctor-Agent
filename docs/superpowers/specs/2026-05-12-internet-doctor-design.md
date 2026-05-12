# Internet Doctor — 产品设计文档

家庭网络智能诊断 AI Agent，自动检测、分析和修复网络问题。

## 1. 产品定位

- **目标用户**：家庭用户，覆盖普通用户（简洁模式）和技术爱好者（高级模式）
- **核心价值**：安装即用的网络问题自动诊断和修复，让用户不再需要理解网络知识就能享受优质网络
- **商业模式**：开源免费，用户自带 LLM API Key（Claude / GPT / DeepSeek 等）或使用 Ollama 本地模型（零成本、完全离线）
- **技术栈**：Go（Core + Agent） + React（Dashboard） + SQLite（存储） + gRPC（通信）

## 2. 数据采集与隐私

### 2.1 采集范围

- **采集范围**：网络元数据（带宽/延迟/丢包/DNS）+ 应用层识别（识别流量属于哪个应用，但不看具体内容）
- **不采集**：用户浏览内容、聊天记录、文件内容等任何隐私数据
- **数据存储**：全部本地存储（SQLite），不上传任何数据到云端
- **用户控制**：可在设置中关闭应用识别，退回到纯元数据模式

### 2.2 数据流向与 LLM 隐私声明

使用 LLM API 意味着诊断上下文会发送到第三方服务器，必须让用户清楚知道这一点。

**发送给 LLM 的数据（示例）**：
- 结构化指标："下载速度 503Mbps，签约带宽 1000Mbps，WiFi 信道 6，干扰源 3 个"
- 设备信息："路由器型号 AX3000，固件版本 x.x.x"
- 诊断上下文："最近 24 小时出现 3 次速度异常"

**不发送给 LLM 的数据**：
- 用户的 IP 地址、MAC 地址
- 具体访问的域名或 URL
- 任何可识别个人身份的信息

**安装向导中的显式同意步骤**：
1. 配置 API Key 时，明确告知："您的网络诊断数据将发送至 [所选 LLM 提供商] 的服务器进行分析"
2. 展示一个数据样例，让用户看到实际会发送什么
3. 提供"仅本地模式"选项（使用 Ollama），完全不发送任何数据到外部
4. 用户必须勾选同意后才能继续

**合规注意事项**：
- 应用流量识别（识别哪个 App 在使用网络）在部分国家/地区属于需要告知的数据处理行为
- 安装向导需要根据用户所在地区展示对应的隐私政策
- 用户可以随时在设置中查看"最近发送给 AI 的数据"日志

## 3. 系统架构

插件化分布式架构，四层设计：

```
☁️ 云端 AI 层
   Claude / GPT / DeepSeek（用户自带 API Key）
        ▼ API 调用  ▲ 诊断结果
🧠 Core 层（PC / NAS / 路由器）
   ┌─────────────┬──────────────┬────────────┬────────────┐
   │ Plugin Mgr  │ AI Orchestr  │ Web Server │  SQLite    │
   ├─────────────┴──────────────┴────────────┴────────────┤
   │ 插件区: 测速 | DNS | WiFi | 路由器对接 | 应用识别 | QoS │
   └──────────────────────────────────────────────────────┘
        ▼ 指令下发  ▲ 数据上报（gRPC / mDNS 发现）
📡 Agent 层（各终端设备）
   路由器 Agent | PC/Mac Agent | NAS Agent | 手机 Agent
        ▼ 通知推送 / 操作确认
👤 用户交互层
   Web Dashboard | AI 对话 | 通知系统 | 网络拓扑图
```

## 4. Core 内核设计

Core 是一个 Go 二进制，包含轻量内核 + 插件系统。

### 4.1 内核组件

**Plugin Manager**
- 插件发现与注册（扫描插件目录）
- 生命周期管理：加载 → 启动 → 运行 → 停止 → 重启
- 健康检查与自动恢复（插件崩溃后自动重启）
- 依赖关系解析（插件 A 依赖插件 B 则 B 先启动）
- 热插拔支持（运行时安装/卸载插件）

**Event Bus**
- 发布/订阅模式，插件间解耦通信
- 事件类型注册与路由
- 支持同步事件（请求/响应）和异步事件（fire-and-forget）
- 事件持久化到 SQLite，支持回放（调试用）

**Scheduler**
- Cron 风格定时任务调度
- 触发插件定时采集（如每 30 分钟测速）
- 智能调频：检测到异常时自动缩短采集间隔

**Config Manager**
- 全局配置 + 插件级配置，YAML 格式
- 配置热更新（修改后无需重启）
- API Key 安全存储（使用系统 keyring，不明文存储）
- 配置导入/导出（支持 Core 迁移到其他设备）

### 4.2 插件系统

**插件类型**

| 类型 | 职责 | 示例 |
|------|------|------|
| Collector | 从设备/网络采集原始数据 | 测速、WiFi 扫描、流量统计 |
| Analyzer | 处理采集数据，发现异常模式 | 带宽异常检测、DNS 污染识别 |
| Executor | 执行优化/修复操作 | DNS 切换、WiFi 信道调整、QoS 下发 |
| Notifier | 推送诊断结果和操作建议 | WebSocket、Telegram、邮件 |

**插件通信方式**

进程外插件，通过 gRPC 与内核通信（Unix Socket on Linux/macOS，Named Pipe on Windows）。避免 Go 原生 plugin 包的跨平台兼容问题。每个插件是独立进程，崩溃不影响内核。

**插件接口（gRPC Proto）**

```protobuf
service Plugin {
  rpc Init(PluginConfig) returns (Status);
  rpc Start() returns (Status);
  rpc Stop() returns (Status);
  rpc HealthCheck() returns (HealthStatus);
  rpc Execute(Action) returns (Result);       // Executor 专用
  rpc Collect() returns (stream Metric);      // Collector 专用，流式上报
}
```

**插件清单（plugin.yaml）**

```yaml
name: speed-test
version: 1.0.0
type: collector
description: 宽带测速诊断
platforms: [linux, darwin, windows]
schedule: "*/30 * * * *"
dependencies: []
risk_level: low          # low=自动执行, high=需用户确认
events:
  publishes: [speed.result, speed.anomaly]
  subscribes: [schedule.trigger]
```

## 5. AI 编排器

### 5.1 组件

**LLM Adapter**
- 统一接口，底层适配多模型（Claude / GPT / DeepSeek / Ollama）
- **Ollama 从 MVP 起支持**：降低用户入门门槛，不需要注册任何云服务账号即可体验。诊断质量可能低于云端大模型，但足以覆盖常见场景。安装向导提供三个选项：①检测到本地 Ollama → 推荐使用 ②已有 API Key → 填入 ③都没有 → 引导安装 Ollama
- API Key 轮换与降级策略（主模型不可用时切备选，云端不可用时可 fallback 到 Ollama）
- Token 用量追踪与预算控制（防止意外消耗过多）
- 请求缓存：相似问题复用上次诊断结果

**Context Builder**
- 聚合多 Agent 上报的数据，构建结构化诊断上下文
- 融合信息：网络拓扑 + 设备状态 + 历史基线 + 当前指标
- 智能裁剪：移除无关数据，控制 Prompt Token 消耗
- System Prompt 模板管理（不同诊断场景用不同模板）

**Tool System**
- 每个 Executor 插件自动注册为 AI 可调用的 Tool
- AI 自主决策调用哪个工具、传什么参数
- risk_level 拦截：高风险操作暂停，推送确认请求给用户
- 执行结果反馈给 AI 做后续判断

### 5.2 诊断模式：ReAct 循环

```
Observe ← Context Builder 提供当前网络状态快照
Think   ← AI 分析可能的根因（LLM 推理）
Act     ← 调用 Tool 采集更多数据 或 执行修复
Verify  ← 对比修复前后数据，确认是否解决
↻ 未解决 → 回到 Observe 带新数据继续（默认最多 5 轮，可配置）
```

### 5.3 诊断置信度与边界处理

网络问题的根因往往是概率性的，AI 可能给出错误结论。必须显式处理不确定性。

**置信度分级**

AI 每次诊断输出必须包含置信度（由 Prompt 约束 + 结构化输出）：

| 置信度 | 含义 | 行为 |
|--------|------|------|
| 高（>80%） | 根因明确，数据充分 | 低风险操作自动执行，高风险提示确认 |
| 中（40-80%） | 可能的根因，但证据不完全 | 仅建议，不自动执行任何操作 |
| 低（<40%） | 无法确定根因 | 进入 fallback 流程 |

**低置信度 Fallback 行为**

1. 明确告知用户"无法确定根因"，不要猜测
2. 列出已排除的可能性（"排除了 DNS 问题和 WiFi 信道干扰"）
3. 建议进一步排查方向（"建议检查网线连接"或"建议联系运营商确认线路"）
4. 提供"导出诊断报告"按钮，方便用户带着数据找专业人员

**用户反馈闭环**

- 每次诊断/修复后，推送结果时附带"已解决 / 未解决"反馈按钮
- 用户点击"未解决"时：
  1. 记录本次诊断方案为"无效"
  2. 排除已尝试的方案，带着失败上下文重新进入 ReAct 循环
  3. 如果连续 2 次"未解决"，降低自动化权限——后续操作全部需用户确认
  4. 如果 3 次"未解决"，进入 fallback 流程，建议人工介入
- 反馈数据持久化到 SQLite，用于改进 System Prompt 和诊断模板

**防误诊机制**

- Verify 阶段必须用客观数据对比（修复前后的测速/延迟数据），不能仅靠 AI 自说自话
- 对于可能的误操作，自动创建恢复点（如 DNS 切换前记录原始配置）
- 历史诊断记录可审计，高级模式用户可以查看完整的 ReAct 推理链

### 5.4 自动化权限

- **低风险（自动执行）**：DNS 切换、WiFi 信道优化、QoS 调整等可回滚操作
- **高风险（需确认）**：重启路由器、修改防火墙规则、联系运营商等

所有自动执行的操作都记录日志，支持一键撤销。

## 6. 测速插件设计

### 6.1 内网测速

- **目的**：定位瓶颈在内网还是外网
- **方式**：Core ↔ Agent 之间 iperf3 内置测速
- **诊断逻辑**：
  - 路由器 → PC 只有 100Mbps → 网线/网口/水晶头问题
  - WiFi 设备只有 200Mbps → 信号/信道/协议问题
  - 内网正常但外网慢 → 排除内网，聚焦 ISP/DNS

### 6.2 外网测速

- **目的**：验证 ISP 带宽是否达标
- **多源交叉验证**：
  - Cloudflare Speed Test（speed.cloudflare.com API）
  - Speedtest.net（Ookla CLI / API）
  - Fast.com（Netflix 测速）
  - 自定义节点（用户可配）
- **策略**：多节点取中位数，避免单点误导

内外网结果联动给 AI 做根因分析。例：内网 950Mbps + 外网 500Mbps → AI 判断内网正常，外网未达标，可能原因及建议。

## 7. Agent 通信协议

### 7.1 发现机制

- **自动**：mDNS 广播 `_internet-doctor._tcp.local`，Core 监听发现新 Agent 后自动配对
- **手动**：Agent 显示配对码，用户在 Dashboard 输入建立连接

### 7.2 通信协议

- **传输层**：gRPC over mTLS，首次配对时自动交换证书
- **数据上报**：双向流式 gRPC，Agent 持续推送指标到 Core
- **指令下发**：Core → Agent RPC 调用（采集请求 / 配置更新 / 执行操作）

### 7.3 离线容错

- **Agent 断连时**：本地缓存采集数据，重连后批量上报
- **Core 离线时**：Agent 继续独立采集，Core 恢复后同步

### 7.4 Agent 上报数据结构

```protobuf
message AgentReport {
  string agent_id = 1;
  string device_type = 2;     // router, pc, nas, mobile
  int64 timestamp = 3;
  NetworkMetrics network = 4; // 带宽/延迟/丢包/DNS
  WiFiMetrics wifi = 5;       // 信号/信道/连接数
  SystemMetrics system = 6;   // CPU/内存/网卡
  repeated AppTraffic apps = 7; // 应用流量识别结果
}
```

## 8. 用户交互层

### 8.1 双模式 Dashboard

**简洁模式（普通用户）**
- 大状态指示器（表情 + 颜色表示网络好坏）
- 最近动态卡片列表（做了什么、有什么待处理）
- 待处理事项带操作按钮（如"联系运营商"）
- 底部 AI 对话入口

**高级模式（技术用户）**
- 顶部 Tab 导航：概览 / 拓扑 / 设备 / 流量 / 日志 / 插件
- 实时指标面板：内网吞吐、外网带宽、延迟、丢包率
- 网络拓扑图：ISP → 光猫 → 路由器 → 各终端，实时状态标注
- 设备列表：IP / 带宽占用 / 在线状态
- 历史趋势图表

两种模式随时切换，数据和状态完全共享。

### 8.2 AI 对话

- 基于已采集的历史数据回答，不是通用聊天
- AI 回复内嵌可操作按钮（一键应用 QoS、调整备份时间等）
- 区分操作类型：可自动执行 / 需确认 / 硬件建议
- 支持上下文连续对话

### 8.3 通知系统

**通知分级**

| 级别 | 场景 | 推送方式 |
|------|------|----------|
| 紧急 | 网络中断、安全威胁 | 全渠道立即推送 |
| 警告 | 带宽异常、设备离线、需确认操作 | 主要渠道推送 |
| 信息 | 自动优化完成、日报/周报 | 安静推送 |
| 静默 | 常规采集日志 | 仅 Dashboard 可见 |

**推送渠道**
- 系统通知（PC/Mac/手机原生推送）
- WebSocket（Dashboard 实时更新）
- Telegram / WhatsApp Bot（可选插件集成）
- 微信推送（可选插件集成）
- 邮件（日报/周报摘要）
- Webhook（对接 Home Assistant 等）

**通知卡片**：包含诊断摘要 + "查看详情"按钮 + "撤销操作"按钮。

**用户可配**：免打扰时段、按级别过滤、合并同类通知。

### 8.4 断网通知

本地网络中断时 Core 无法发送通知，通过以下机制解决：

- **心跳探针插件**：Core 定期向外部端点发心跳（如 Healthchecks.io），超时则由外部服务触发 Telegram/邮件通知
- **自建探针**：Cloudflare Workers / Vercel Edge Function 接收心跳，超时告警
- **手机 Agent 补充**：WiFi 断了但 4G/5G 可用时，手机 Agent 直接通过移动数据发通知

以上均作为 Notifier 插件实现，用户按需安装。

## 9. 首次安装流程

1. 用户在任意设备下载安装器（PC 桌面应用 / 浏览器访问）
2. 安装向导自动扫描局域网，检测用户家庭环境
3. 推荐 Core 部署位置：
   - 发现 NAS → 推荐部署到 NAS（24 小时在线）
   - 发现 OpenWrt 路由器 → 可选部署到路由器
   - 都没有 → 部署在当前 PC
4. 用户确认后，向导自动完成部署
5. Core 启动，开始发现网络设备，引导安装 Agent
6. 每台设备安装 Agent：浏览器下载 / 扫二维码 / 粘贴 Docker 命令
7. Agent 通过 mDNS 自动发现 Core 并配对

**Core 支持无缝迁移**：导出配置 → 新设备导入 → 旧设备自动降级为 Agent。

### 9.1 渐进式可见性

- 只装 Core（无路由器 Agent）→ 通过路由器管理页面对接 + 外部探测，覆盖约 70% 诊断能力
- Core 主动提示用户补装 Agent 以解锁更深度诊断
- 用户不会因为"没装齐"就觉得产品没用

## 10. 分期规划

### Phase 1 — MVP（6-8 周）

目标：PC 单平台跑通完整闭环。

**Core 内核**：Plugin Manager + Event Bus + Scheduler + Config Manager + SQLite + Web Server

**AI 编排器**：LLM Adapter（Claude + OpenAI + Ollama 本地模型）+ Context Builder + Tool System + ReAct 循环 + 置信度系统 + 用户反馈闭环

**内置插件（8 个）**：
- Collector：内网链路检测（网口协商速率 + 到网关带宽测试）、外网测速（CF + Speedtest）、DNS 检测、Ping/Traceroute
  - 注：MVP 无多设备 Agent，内网测速为 PC → 网关的单链路检测；完整的 iperf3 多点互测在 Phase 2 引入
- Analyzer：带宽异常检测、DNS 异常分析
- Executor：DNS 切换
- Notifier：WebSocket 推送

**Dashboard**：简洁模式首页 + AI 对话界面 + 设置页 + 安装向导

**部署形态**：PC 桌面应用（Go 后端 + 内嵌 React 前端），支持 macOS / Windows / Linux

**不包含**：路由器/NAS/手机 Agent、外部通知、网络拓扑图

### Phase 2 — 多设备 & 高级功能（8-12 周）

- 路由器 Agent（OpenWrt）+ NAS Agent（Docker 镜像）
- Agent ↔ Core gRPC 通信 + mDNS 自动发现
- Core 支持 Docker 部署
- **路由器 Web 管理页面对接框架**（见 10.1 路由器碎片化策略）
- 新增插件：WiFi 信号扫描、应用流量识别、路由器状态采集、WiFi 信道优化、QoS 管理、Telegram/邮件通知、心跳探针
- Dashboard：网络拓扑图、高级模式完整页面、历史趋势图表、移动端响应式适配

### Phase 3 — 生态 & 社区（持续迭代）

- 插件市场 + 开发 SDK + 文档
- 品牌路由器适配插件（小米/华硕/TP-Link/中兴光猫等，社区驱动）
- Home Assistant 集成
- 手机 Agent（iOS / Android）
- 运营商报修辅助（话术 + 一键拨号）
- 安全扫描（端口/漏洞检测）
- 匿名网络质量大盘（opt-in）
- 多语言支持（i18n）

### 10.1 路由器碎片化策略

路由器碎片化是本产品覆盖率的核心风险，必须正视。

**现实情况**：
- OpenWrt 仅覆盖一小部分技术用户的路由器
- 大量家用路由器使用闭源固件（小米/TP-Link/华为/中兴光猫等）
- 这些路由器能暴露的接口差异巨大：有些有 Web API，有些只有 Web 管理页面，有些连 SSH 都没有

**分层应对策略**：

| 层级 | 覆盖范围 | 方式 | 阶段 |
|------|----------|------|------|
| L0 无 Agent | 所有路由器 | 外部探测（ping/traceroute/speedtest），不需要任何路由器权限 | Phase 1 |
| L1 Web 管理页面 | 大部分路由器 | Core 登录路由器管理页面，通过页面解析或 API 获取状态（SNMP / UPnP / Web scraping） | Phase 2 |
| L2 Agent 部署 | OpenWrt / 梅林 | 原生 Agent 运行在路由器上，完整数据采集和指令执行 | Phase 2 |
| L3 品牌深度适配 | 特定品牌 | 专用插件适配品牌 API（如小米路由器 API、华硕 AiMesh API） | Phase 3 |

**L1 是关键层**——它不需要在路由器上装任何东西，通过 Web 管理页面就能获取大部分状态信息。Phase 2 应重点投入 L1 的路由器适配框架，定义标准化的 Router Adapter 接口，让社区可以贡献不同品牌的 Adapter 实现。

**Router Adapter 接口**：
```go
type RouterAdapter interface {
    Detect(ip string) (RouterInfo, error)     // 自动识别路由器品牌/型号
    Login(credentials Credentials) error       // 登录管理页面
    GetStatus() (RouterStatus, error)          // 获取路由器状态
    GetClients() ([]Client, error)             // 获取连接设备列表
    GetWiFiInfo() (WiFiInfo, error)            // 获取 WiFi 配置和信号
    SetWiFiChannel(channel int) error          // 设置 WiFi 信道（如果支持）
}
```

先实现 3-5 个最常见品牌的 Adapter（TP-Link / 小米 / 华硕 / OpenWrt / 运营商光猫），覆盖国内 70%+ 的家庭路由器。
