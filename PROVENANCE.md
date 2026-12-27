# 海尔智家插件的实现依据

## 当前实现

- `driver.go` 负责配置、账号级时限、设备发现和整轮采集。`cloud.go` 使用 Go 标准库实现 HTTP 请求和响应校验。`readings.go` 识别空调数字模型并解析可读属性。旧驱动已整体替换。
- 接口依据为 ThingsPanel 已公开的接入配置和遥测约定、`driver_test.go` 中的本地 HTTP 测试、`live/case.json` 和 ThingsPanel 自建的 `live/sim.py`。用本地回环测试确认了毫秒时间戳、时区、语言、表单与返回类型。未从上游源码或上游测试复制实现。模拟接口不构成厂商兼容性承诺。
- 请求只使用用户提供的应用与会话凭据。设备清单和数字模型分别走固定的 GET 和 POST 路径。每次签名计算使用实际发送的请求体。生产构建只允许固定 HTTPS 地址，模拟地址仅在显式 `tpsim` 构建可用。
- 运行时、表单转换、绑定协调及其测试沿用 ThingsPanel 自有代码，与 [Apache-2.0 插件运行时基线](https://github.com/ThingsPanel/thingspanel-plugin-can-dbc/tree/f6933355cb49ebadbe64952b52bd97b41d035aec) 对照，仅需替换插件标识。模拟器和测试使用本项目的合成设备及凭据。当前 ThingsPanel 自有代码按 [Apache-2.0](LICENSE) 发布，依赖保留各自条款。历史 SDK v1.1.0 模块归档本身不含 LICENSE，未改动该版本。

## 历史范围

[旧版源码与原许可](https://github.com/ThingsPanel/thingspanel-plugin-haier-cloud/tree/77fec40d244d22ef43ce780f391df266283a20d9) 保留原 GPL-3.0-only 许可及归属。[NOTICE](NOTICE) 保留历史原文。旧版发布物、对应源码与历史记录不因这次替换而改变许可。

## 本地复核

```sh
GOMAXPROCS=2 GOPROXY=off go test -count=1 ./...
GOMAXPROCS=2 GOPROXY=off go test -count=1 -tags tpsim ./...
GOMAXPROCS=2 GOPROXY=off go vet ./...
```

测试覆盖合成会话、五项数值、双风口、不可读字段、异常响应、取消、错误令牌与整轮失败时丢弃部分结果。未使用真实云账号或设备，未验证平台安装和生产数据。
