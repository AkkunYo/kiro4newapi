# v0.1.3

- 修复 New API 渠道编辑中的提供商选择页因模型元数据为 `null` 而崩溃。
- 声明 `auto` 作为默认模型候选，账号可用模型通过“获取模型列表”查询。
- 增加宿主元数据序列化回归检查。更新插件后刷新管理页。

Fixes the channel provider picker crash caused by null model metadata. Declares `auto` as a default choice, with account models available through Fetch from Upstream. Refresh the console after updating the plugin.

# v0.1.2

- 新建渠道默认使用 `management.<region>.kiro.dev`，推理与签名重试自动使用配套 `runtime` 域。
- 保留已配置的 AWS Base URL；模型分页、额度查询及区域重试保持所选域名体系。
- 模型列表使用配置的客户端版本；额度查询遇到版本淘汰时再用该版本重试。
- 保留 Claude Code 的 ToolSearch 结构化引用，映射不兼容的工具调用 ID，按轮次过滤重复和孤立的结果。
- OpenAI 流式请求默认保留上游原生推理；显式关闭推理时不输出原生推理内容。宿主验证新增 rc.52。
- 兼容模型分页中的 `null` 集合；新增两套域名、两个区域的实际宿主路由测试。
- 已有渠道需在升级后修改 Base URL 才会切换；真实账号兼容性尚未验证。

New channels default to the Kiro management host with matching runtime inference. Existing AWS bases remain supported. Model/usage retries stay within one domain family; host tests cover both families and regions. Existing channels need a Base URL change after upgrading. Live-account compatibility remains unverified.

# v0.1.1

- 修复 Chat Completions 的原始 reasoning_effort 被宿主预算转换覆盖；保留 Grok max 映射与 GPT none 原生参数。
- 修复 Responses 缓存写入 Token 遗漏；部分用量字段缺失时继续估算，显式零值保留。
- 拒绝 IDC 凭据导入 Social 渠道，避免发送到错误的认证端点。
- 将 AWS 错误事件、空响应流和异常用量明确报告为错误；保留合法的隐藏推理空答案。
- 按具体工具调用配对历史结果，避免重复 ID 留下未回答调用。
- 新增 New API rc.50 / rc.51 完整请求与响应链路验证，覆盖 AWS 帧、三种协议、工具和用量。

验证使用模拟上游和实际宿主运行时，未用真实 Kiro 账号测试。Profile ARN 等边界见 README。

Fixes explicit Chat reasoning effort, native GPT none, cache-write and partial token accounting, mismatched IDC imports, silent AWS errors/empty streams, and reused tool IDs in history. Adds complete host conversion tests for rc.50 and rc.51. Synthetic upstream validation only; live-account and host limitations remain documented.
