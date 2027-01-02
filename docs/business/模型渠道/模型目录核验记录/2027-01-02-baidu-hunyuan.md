# 百度与腾讯混元模型目录核验

核验日期为 2027-01-02（UTC）。本次定时周期分配的供应商为 `baidu` 与 `hunyuan`。只核对官方公开模型目录、价格、生命周期、能力、模态与端点资料；未访问生产数据库或服务，未启用渠道、渠道端点、渠道模型或分组路由，也未修改运行默认值、应用逻辑、既有快照或历史核验记录。

## 检索与官方来源

分别检索并读取了以下供应商资料范围：

- `baidu`：千帆模型列表、模型服务计费、模型版本升级及退役机制、文本生成 API 与 Responses API。
- `hunyuan`：腾讯云 TokenHub 模型列表、模型价格、语言模型协议概览、TokenHub 迁移指南、旧版本模型下线公告及混元视觉模型下线公告。

| 项目 | 供应商 | 官方链接 | 核验时间（UTC） | 核验范围 |
| --- | --- | --- | --- | --- |
| 模型列表 | `baidu` | https://cloud.baidu.com/doc/qianfan/s/rmh4stp0j | 2027-01-02 15:00:46 | 页面更新时间 2026-12-30；ERNIE 旗舰文本与深度思考模型 ID、上下文、最大输入输出 |
| 价格页 | `baidu` | https://cloud.baidu.com/doc/qianfan/s/wmh4sv6ya | 2027-01-02 15:00:46 | 页面更新时间 2026-12-22；人民币/百万 token、高峰与空闲时段、缓存命中、输入分档与活动价 |
| 生命周期公告 | `baidu` | https://cloud.baidu.com/doc/qianfan/s/zmh4stou3 | 2027-01-02 15:00:47 | 页面更新时间 2026-12-03；模型退役记录、退役日期与推荐替换模型 |
| 文本生成 API | `baidu` | https://cloud.baidu.com/doc/qianfan-docs/s/Mm8r1mejk | 2027-01-02 15:04:54 | 页面更新时间 2026-06-08；`/v2/chat/completions` 文本生成调用范围 |
| Responses API | `baidu` | https://cloud.baidu.com/doc/qianfan-api/s/dmwbl48vd | 2027-01-02 15:04:55 | `/v2/responses` 与联网搜索工具支持模型说明；未据此声明完整 Responses 模型端点范围 |
| 模型列表 | `hunyuan` | https://cloud.tencent.com/document/product/1823/130051 | 2027-01-02 15:03 | 页面更新时间 2026-12-29 20:29:00；Hy4/Hy4.1 flash 等模型 ID、能力、上下文与最大输入输出 |
| 模型价格 | `hunyuan` | https://cloud.tencent.com/document/product/1823/130055 | 2027-01-02 15:03 | 页面更新时间 2026-12-31 14:15:00；人民币/百万 token、缓存命中、Hy4 限时折扣说明 |
| 协议概览 | `hunyuan` | https://cloud.tencent.com/document/product/1823/130079 | 2027-01-02 15:03 | 页面更新时间 2026-12-25 14:45:01；Chat Completions、Responses、Messages 支持矩阵与广州/新加坡 Base URL |
| 迁移指南 | `hunyuan` | https://cloud.tencent.com/document/product/1823/131382 | 2027-01-02 15:03 | 页面更新时间 2026-08-05 15:37:30；原平台迁移 TokenHub、兼容 SDK Base URL 与不再支持模型 |
| 旧版本下线公告 | `hunyuan` | https://cloud.tencent.com/announce/detail/2301 | 2027-01-02 15:03 | 46 款旧版本模型及套餐内 `hunyuan-t1`、`hunyuan-turbos` 于北京时间 2026-06-22 00:00 停止服务 |
| 旧版本切换公告 | `hunyuan` | https://cloud.tencent.com/announce/detail/2305 | 2027-01-02 15:03 | `hunyuan-T1-latest`、`hunyuan-turbos-latest` 等旧模型于北京时间 2026-06-26 00:00 起不再支持调用 |
| 多款旧版本下线公告 | `hunyuan` | https://cloud.tencent.com/announce/detail/2602 | 2027-01-02 15:03 | `hy3`、`hunyuan-role-latest` 等模型于北京时间 2026-12-30 00:00:00 起下线，推荐迁移至 `hy4` 或 `hy4-flash` |
| 视觉模型下线公告 | `hunyuan` | https://cloud.tencent.com/announce/detail/2417 | 2027-01-02 15:03 | 旧版 HY 系列图片模型于北京时间 2026-09-15 00:00 起下线；未据此推断规格化旧 ID 的别名 |
| 旧版本视觉模型下线迁移指引 | `hunyuan` | https://cloud.tencent.com/document/product/1823/135600 | 2027-01-02 15:03 | 页面更新时间 2026-08-21 15:43:10；旧版图片模型 2026-09-15、HY 系列视频模型 2026-09-21 下线时间与迁移映射表确认旧版 ID，未推断规格化别名 |

## 核验结果

### 百度千帆

官方模型列表与价格页确认 `ernie-5.5-flash-preview` 仍为当前旗舰文本与深度思考模型，上下文和最大输出均为 1M token。价格页在线推理标准价按高峰与空闲时段分别列出：

| 时段标签 | 输入 | 命中缓存 | 输出 | 单位与币种 |
| --- | ---: | ---: | ---: | --- |
| 高峰时段 8:00-22:00 | 2 | 0.2 | 8 | CNY/百万 token |
| 空闲时段 22:00-次日 8:00 | 1 | 0.1 | 4 | CNY/百万 token |

本次将高峰与空闲价位登记为 `time_window=peak` 与 `time_window=off_peak` 价格组件，并保留无条件缓存命中基准组件。官方页面只给出上述时钟边界，未明确这些时段使用的 IANA 时区或北京时间，故未填写 `price_window`，也未从运行环境或渠道配置推断时区；时段边界与待确认时区保留在本记录中。价格页另列限时活动价与批量推理活动价，本次未将活动价混入标准价。

`ernie-light-dt-1.0` 与 `ernie-5.1` 的模型 ID、输入长度分档、缓存命中价和人民币/百万 token 单位均与既有目录一致，本次保持。百度官方文本生成 API 使用 `/v2/chat/completions`，Router 既有目录映射为 `/v1/chat/completions`；Responses API 页面为 `ERNIE-5.5-Flash-Preview` 列出联网搜索工具支持，但本次未据此扩展完整 Responses 端点声明，保持既有 Chat 端点。

生命周期表显示既有 Router 模型 `ernie-4.5-turbo-128k` 已于 2026-10-29 退役（官方建议替换为 DeepSeek-V4.1-Flash），`ernie-x1.1-preview` 已于 2026-09-29 退役（建议替换为 ERNIE-5.1）。两者当前由硬编码运行默认状态标为 `active`，修改状态需要改动 `provider_model_description.go` 中的硬编码生命周期默认值，不在本次允许边界内，故保持原状态且不删除、不隐藏。Router 既有 `ernie-4.5-vl-32k-preview` 与官方退役列表中的 `ERNIE-4.5-Turbo-VL-32K` 名称不完全一致，别名未经官方确认，本次也不改动。

### 腾讯混元

TokenHub 官方模型列表与协议页将 `hy4-flash`（Hy4.1 flash）与 `hy4` 列为当前旗舰模型，均支持深度思考、结构化输出、Function Calling、Cache 缓存与图片理解；上下文窗口 1M token、最大输入 960K token、最大输出 64K token。协议页确认两者原生支持 Chat Completions、Responses 与 Messages 三种协议，因此登记 `/v1/chat/completions`、`/v1/responses` 与 `/v1/messages`，输入模态为文本与图片、输出模态为文本。

| Router 模型 ID | 状态 | 输入/输出（CNY/百万 token） | 缓存命中（CNY/百万 token） | 说明 |
| --- | --- | ---: | ---: | --- |
| `hy4-flash` | `active` | 0.5 / 2 | 0.02 | 新增；高峰与空闲统一目录价，无时段条件 |
| `hy4` | `active` | 6 / 18 | 0.3 | 新增；目录价按官方表格登记 |

官方价格页注明 `Hy4` 限时折扣延长至 2027-03-31 23:59:59（北京时间），期间按目录价 50% 结算，届满后恢复目录价。页面未公布本次折扣的开始日期，也没有可由 Router 当前请求元数据稳定匹配的折扣条件，本次不将折扣写入价格组件，保留目录价并在后续事项中跟踪。`hy4-flash` 与 `hy4` 未公布峰谷时段、地区差价或基础价生效/失效日期，相关字段均保持未填写。

腾讯云迁移指南说明原混元平台迁移至 TokenHub，兼容 SDK 的 `base_url` 使用 `https://tokenhub.tencentmaas.com/v1`；协议页同时列出广州 `https://tokenhub.tencentmaas.com/v1` 与新加坡 `https://tokenhub-intl.tencentmaas.com/v1` 两个接入地域。本次将供应商记录的基础地址、官方模型页和价格页更新为 TokenHub 广州入口及对应公开文档；新加坡入口留由渠道按接入地域配置，不改动任何渠道端点。

官方公告确认 `hunyuan-t1`、`hunyuan-turbos` 已于北京时间 2026-06-22 00:00 停止服务，`hunyuan-T1-latest`、`hunyuan-turbos-latest` 于 2026-06-26 00:00 起不再支持调用，`hy3`、`hunyuan-role-latest` 等于 2026-12-30 00:00:00 起下线并推荐迁移至 `hy4` 或 `hy4-flash`。Router 既有 `Hunyuan-T1`、`Hunyuan-T1-latest`、`Hunyuan-TurboS`、`Hunyuan-TurboS-latest` 使用首字母大写 ID，且运行默认状态硬编码返回 `active`；大小写映射未经官方声明，修改状态又需要改动运行默认值，故本次保持这些既有模型不变，不删除、不隐藏。既有 `Hunyuan-Image`、`Hunyuan-Video` 未在所查官方下线列表中精确匹配到同名 ID，未推断别名或生命周期。`hy3` 已在本次核验日前停止服务，本次不新增该退役模型。

## 路由兼容性核验

| 核验项 | 结论 | 证据或待办 |
| --- | --- | --- |
| 协议适配器 | `hy4`/`hy4-flash` 需 TokenHub 协议接入；`ernie-5.5-flash-preview` 沿用既有 Chat 映射 | Router 仍保留旧腾讯混元协议适配器；新增 TokenHub 目录行不代表现有渠道可直接路由，需独立适配与渠道验证 |
| Router 端点 | 目录已登记官方确认路径 | `hy4`/`hy4-flash` 登记 Chat、Responses、Messages；`ernie-5.5-flash-preview` 保持 Chat |
| 请求格式与 usage | 待渠道验证 | 官方协议页说明 TokenHub 兼容 Chat Completions、Responses 与 Messages 协议及 `reasoning_content`/缓存 usage 差异，未本轮做渠道实测 |
| 模型测试 | 待渠道验证 | 未启用或修改任何渠道，未进行生产调用 |

供应商目录 migration 不自动启用渠道模型、渠道端点或分组模型。新增目录行只表示官方模型可供管理员选择，不代表已有渠道可以调用。

## 增量迁移

新增迁移版本为 `202701021600_refresh_baidu_hunyuan_catalog`，仅以字面量参数 `"baidu", "hunyuan"` 刷新这两个供应商的目录。迁移遵循 `202612231200_refresh_zhipu_deepseek_catalog` 的增量模式，新增快照 `provider_catalog_refresh_20270102_baidu_hunyuan.json` 并在加载器中追加；同日既有快照 `provider_catalog_refresh_20270102.json` 保持未修改。迁移只更新供应商目录表 `providers`、`provider_models` 与 `provider_model_price_components`，不创建或修改渠道模型、渠道端点、分组模型、分组路由或渠道人工覆盖价。

本次既有目录变更 1 个百度模型：`baidu/ernie-5.5-flash-preview` 新增高峰与空闲时段文本及缓存命中价组件；新增 2 个腾讯混元模型：`hunyuan/hy4-flash`、`hunyuan/hy4`，并更新腾讯混元供应商的 TokenHub 基础地址与官方模型/价格链接。未新增或删除其它模型，未删除、隐藏或标记任何模型为已删除。`provider_model_description.go`、运行默认值、归一化、应用逻辑、既有快照与既有核验记录均未修改。

既有定向测试 `provider_catalog_refresh_20261227_test.go` 中 `ernie-5.5-flash-preview` 的合并后价格组件数量期望由 1 更新为 5，并改为按条件精确查找无条件缓存命中组件，未放宽断言。

## 测试

以下受影响的定向 Go 测试已实际执行并通过：

- `GOPATH=/data/yeying-router/go GOCACHE=/tmp/go-build go test ./internal/admin/model -run 'TestProviderCatalogRefresh20270102BaiduHunyuan|TestProviderCatalogRefresh20261227' -count=1`
- `GOPATH=/data/yeying-router/go GOCACHE=/tmp/go-build go test ./internal/admin/model -run 'TestLoadProviderMigrationSeedsFromSnapshot|TestMergeProviderMigrationSeedSets|TestProviderCatalogRefresh20270102|TestProviderCatalogRefresh20261227' -count=1`
- `GOPATH=/data/yeying-router/go GOCACHE=/tmp/go-build go test ./internal/admin/model -run 'Test.*(Provider|Migration|Pricing|Catalog)' -count=1`

全量 `go test ./internal/admin/model` 未在本次沙箱运行；按定时周期约定由控制器在专用沙箱执行。

## 后续事项

- 在允许修改运行默认值的独立生命周期迁移中，处理百度 `ernie-4.5-turbo-128k`、`ernie-x1.1-preview` 与腾讯混元 `Hunyuan-T1`、`Hunyuan-T1-latest`、`Hunyuan-TurboS`、`Hunyuan-TurboS-latest` 的 `deprecated` 状态，并核对大小写与官方模型 ID 的稳定映射；不删除历史目录行。
- 确认百度 `ernie-4.5-vl-32k-preview` 与官方 `ERNIE-4.5-Turbo-VL-32K` 是否存在官方别名关系，以及腾讯混元 `Hunyuan-Image`、`Hunyuan-Video` 与当前 HY 系列模型 ID 的对应关系。
- 核对百度千帆高峰/空闲时段的官方 IANA 时区，并在明确后补写 `price_window`；当前只登记 `time_window=peak` 与 `time_window=off_peak` 标签及价格。
- 核对腾讯混元 `Hy4` 限时折扣的开始日期与稳定匹配条件，再决定是否作为条件价格组件迁移；同时设计 TokenHub 广州/新加坡地域接入与旧腾讯混元适配器的独立兼容变更。
