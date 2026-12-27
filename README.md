# ThingsPanel 海尔智家接入

[在 ThingsPanel 资源中心查看海尔智家云端空调的接入说明](https://r.thingspanel.cn/marketplace/plugins/device/haier-cloud)

使用用户已有且已获授权的海尔会话，发现账号内的在线空调，从海尔云数字模型采集数值。首版聚焦空调，不登录、不刷新令牌、不写设备、不建立控制 WebSocket。

代码基于 Feiyudevs/MiHomeHub `a73bd5937b8a4578ea0eda41739b5fb4fdfba292` 的海尔协议实现移植，采用 **GPL-3.0-only**；归属、参考文件和修改声明见 `NOTICE`，完整许可证见 `LICENSE`。随产品分发时应满足 GPL 源码等义务。

## 接入配置

ThingsPanel 创建服务接入点，填写以下配置，再发现并绑定设备。配置必须来自用户已授权会话和有权使用的应用；本插件不获取或内置实际应用密钥。与会话不匹配的 appId、appKey 或 clientId 将被云端拒绝。

| 字段 | 必填 | 含义 |
| --- | --- | --- |
| `source_id` | 是 | 接入点唯一编号，不同账号/来源分别设置，绑定后保持固定 |
| `access_token` | 是 | 已授权会话的 accessToken |
| `app_id` | 是 | 该会话对应的应用 appId |
| `app_key` | 是 | 用户有权使用的应用 appKey，密码输入 |
| `client_id` | 是 | 该授权会话 clientId |
| `timeout_ms` | 否 | Discover 或 Collect 整轮总时限，100–10000 毫秒，默认 10000 |

凭据通过接入点配置注入；不要提交到 Git、截图或日志。错误信息不回显云端正文、令牌、密钥或包含凭据的 URL。令牌失效时更新接入点授权会话；本版本不保存、刷新或尝试绕过授权。凭据字段禁止回车、换行、空字符及首尾空白。

设备 `remote_id` 为海尔 `deviceId`，由发现结果保存；平台设备编号由协议、`source_id` 和该 ID 稳定生成，沿用已有 Go 运行时绑定、撤销绑定、配置更新及 MQTT 上报逻辑。运行时按接入点批量调用 Collect，默认每 10 秒发起一轮；请先确认账号设备数量与云端配额适用，大量接入前请验证轮询频率和限流策略。

## 实际协议与采集字段

生产固定访问 `https://uws.haier.net`，保留系统 TLS 证书校验，不支持 HTTP、自签名放行或自定义生产端点；拒绝 HTTP 重定向，防止凭据被转发。

1. `GET /uds/v1/protected/deviceinfos` 取得清单及明确在线状态。
2. `POST /shadow/v1/devdigitalmodels`，请求体 `{"deviceInfoList":[{"deviceId":"..."}]}`，读取 `detailInfo[deviceId]` 内的 JSON 字符串。
3. 每次按上游方式签名：`sha256(path + exactBody + appId + appKey + timestamp)`，携带 accessToken、appId、appKey、clientId、20 位 sequenceId、timestamp、timezone 和 language；POST 签名与发送使用同一份紧凑 ASCII JSON。

空调必须同时具有 `targetTemperature`、`operationMode`，以及 `windSpeed` 或成对的 `windSpeedL` / `windSpeedR` 定义，与上游识别方式一致。其他品类、离线设备跳过，不制造默认读数。首次发现只列在线空调；已绑定但离线的设备不会有新遥测，本插件不额外推断或发布离线状态。

| 数值键 | 含义 |
| --- | --- |
| `indoorTemperature` | 室内温度，℃ |
| `targetTemperature` | 目标温度，℃ |
| `operationMode` | 模式原始整数，沿用该型号的云端定义 |
| `windSpeed` | 单风口风速原始整数 |
| `windSpeedL` / `windSpeedR` | 双风口左右风速原始整数 |
| `onOffStatus` | 开关状态，true/false 或 1/0 转成 1/0 |

仅上报明确 `readable: true` 且有值的上述属性；缺失、不允许读取或 null 的属性不补零。不能解析的数值、NaN/Inf、非整数枚举及无效开关值使本轮失败；不对模式枚举、风速枚举或温度进行跨型号猜测、单位换算或缩放。云端数字模型是快照，未提供独立新鲜度保证。

校验 HTTP 状态与成功码 `retCode: "00000"`，拒绝缺少成功码、缺少在线状态、重复设备/属性、错误设备对应关系、损坏模型、超大响应。每次响应最多 2 MiB，每轮最多 64 台设备，每个模型最多 2048 个属性，串行请求受单轮总时限约束。任一在线设备的协议异常使本轮整体失败，不返回半轮数据；这也意味着同账号内某台异常设备可能阻断其他空调的采集。

## 模拟器及验收

只需要 Go 和 Python 3 标准库，常规测试不接触海尔云：

```sh
GOMAXPROCS=2 go test ./...
GOMAXPROCS=2 go test -tags tpsim ./...
```

第二条会启动本目录 Python 模拟器的随机本地端口，用真实 `Discover` / `Collect` 和 `live/case.json` 断言 5 项数值及错误令牌拒绝。若本机无 Python 3，此项会明确跳过，Go 报文测试仍运行。

独立验收容器中运行：

```sh
python3 live/sim.py
```

模拟器监听 `0.0.0.0:8080`，服务名应设为 **sim-haier-cloud**。`live/case.json` 已含完整配置、`remote_id`、非空数值预期与验收边界，所有字符串凭据都是公开测试占位值。模拟器只实现清单和模型两个只读端点并检查授权头及签名。

需要通过模拟器的插件必须显式构建：

```sh
go build -tags tpsim -o haier-cloud-sim .
```

仅该构建接受 `sim_endpoint`，并限制为 HTTP 的 `sim-haier-cloud` 或本地回环地址。**默认生产构建拒绝 `sim_endpoint`，不会隐式降级 HTTPS。** Dockerfile 默认生产构建，不携带测试标签。模拟器允许 `--port` 指定本地测试端口，默认无需参数。

## 当前交付边界

已验证本地报文与模拟采集，未使用真实海尔账号、实体空调或生产 ThingsPanel；模拟器成功不代表云端兼容性、设备数据新鲜度、限流或生产平台上报已经验收。云端接口随上游实现移植，未获得官方稳定性保证。
