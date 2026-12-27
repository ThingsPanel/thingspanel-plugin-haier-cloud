# Candidate Memory

候选标识：haier-cloud-readonly-20261227（本地候选标识，不是中央记忆 ID）。
状态：已整理为交付候选，待总控接收。当前会话没有 memory_query 或 Candidate Memory MCP 工具，未入中央记忆库，无记忆 ID。

可复用结论：海尔智家首版 ThingsPanel 插件基于 MiHomeHub a73bd5937b8a4578ea0eda41739b5fb4fdfba292 的 GPL-3.0-only 海尔协议，已实现已授权会话的空调只读 HTTP 清单/数字模型采集。生产固定 HTTPS，模拟端点仅 tpsim 构建允许。用户必须提供有权使用且与会话匹配的 appId/appKey/clientId/accessToken；不分发实际 appKey，不登录或自动续期。

证据：指定交付目录 RESULT.md；GOMAXPROCS=2 go test ./... 与带 tpsim 测试通过，Python 标准库模拟器实际联测的 5 项预期数值和错误令牌拒绝通过。

边界：没有真实账号、设备、生产 ThingsPanel 或限流/耐久验收；没有推送、部署和发布镜像。目标目录无 Git 元数据，由总控统一发布。不得把模拟验收描述成真实硬件或云端验收。
