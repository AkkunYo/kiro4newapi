# kiro4newapi

[English](README.en.md)

把 Kiro 账号接入 New API 的原生渠道插件。安装一个 `plugin.js`，由 New API 管理账号、刷新 Token 和转发请求，无需额外运行 CPA 或代理服务。

基于 [kiro4cpa-plugin](https://github.com/AkkunYo/kiro4cpa-plugin) 移植，v0.1.2 的协议参考版本为 [kiro.rs v0.9.11](https://github.com/ZyphrZero/kiro.rs/releases/tag/v0.9.11)。验证宿主为 New API v1.0.0-rc.50、rc.51 和 [rc.52](https://github.com/QuantumNous/new-api/releases/tag/v1.0.0-rc.52)。仅支持任务插件的旧版 New API 无法加载。

## 安装

1. 从 [Releases](https://github.com/AkkunYo/kiro4newapi/releases) 下载 `plugin.js`，或下载 ZIP 中的同名文件。`SHA256SUMS` 用于校验。
2. 在 New API 的插件管理页（`/task-plugins`）上传该文件并启用。插件名称 **Kiro**，标识 `akkunyo-kiro`。
3. 创建绑定此插件的 **插件渠道（类型 61）**。当前源码的 Base URL 默认为 `https://management.us-east-1.kiro.dev`；欧洲区域可设为 `https://management.eu-central-1.kiro.dev`。推理会自动使用同区域的 `runtime` 域。不要填写 `runtime` 地址，也不要添加 `/v1`。
4. 保存渠道配置，按下表登录或添加 Key，然后获取模型列表并配置允许使用的模型、分组和计费价格。
5. 客户端仍使用你的 New API 地址和令牌。Kiro 凭据只保存在网关，不填到客户端。

请使用发布文件或根目录生成的 `plugin.js`；`src/` 中的模块不能单独上传。Kiro Credit 额度与 New API 对客户端的收费价格相互独立，本插件不设置模型价格。

v0.1.3 修复渠道编辑页因空模型元数据而崩溃的问题。更新插件后刷新管理页。默认模型候选为 `auto`，账号实际可用模型通过“获取模型列表”查询。

新域名支持 `us-east-1`、`eu-central-1`。已有渠道的 AWS Base URL 不会被自动改写；升级插件后，把渠道 Base URL 改成上面的 `management` 地址，再重新获取模型列表和查询额度。保留原有凭据及 `profileArn`。需要回退时改回 `https://q.us-east-1.amazonaws.com` 或 `https://q.eu-central-1.amazonaws.com`。模型分页与区域重试只在所选域名体系内进行，Token 刷新地址不变。

## 账号配置

| 配置项           | 用途                                                           |
| ---------------- | -------------------------------------------------------------- |
| `credentialType` | `social`（Google/GitHub）、`builder-id`、`iam` 或 `api_key`    |
| `loginMode`      | `browser` 交互登录，或 `import` 导入刷新凭据                   |
| `authRegion`     | 认证区域，默认 `us-east-1`，与渠道 Base URL 独立               |
| `profileArn`     | 可选的真实 Kiro Profile ARN，按渠道配置                        |
| `startUrl`       | IAM Identity Center 的 `https://<directory>.awsapps.com/start` |
| `clientVersion`  | Kiro 客户端标识，默认 `1.6.42`                                 |

**Google / GitHub：**选择 `social` + `browser`，点击登录。在表单说明中复制并打开授权链接。完成授权后，浏览器跳转到 `http://127.0.0.1:3128/oauth/callback?...` 或 `/signin/callback?...`；即使页面无法打开，也复制地址栏的**完整 URL**，粘贴回登录表单。插件校验 state，并用宿主保管的 PKCE verifier 换取 Token。不要删除回调路径、state 或 `login_option`。开始此流程前，避免其他本地程序占用 3128 端口。

**Builder ID / IAM：**选择相应类型和认证区域，点击登录，按设备码页面完成授权；IAM 还需设置 `startUrl`。轮询、Token 保存和后续刷新由宿主管理。

**导入：**选择正确的凭据类型和 `import`，点击登录并粘贴 JSON。插件会立即刷新验证凭据。Social 至少需要 `refreshToken`；Builder ID / IAM 还需要 `clientId` 和 `clientSecret`。支持现有项目的 `authMethod: "idc"`、`idcRegion` 等字段。下例仅为占位符：

```json
{
  "authMethod": "social",
  "authRegion": "us-east-1",
  "refreshToken": "YOUR_REFRESH_TOKEN"
}
```

**API Key：**选择 `api_key`，在渠道 Key 字段填写 Kiro API Key；无需点击登录。插件使用 `tokentype: API_KEY`，不附加 Profile ARN。

一个渠道内的账号应使用相同凭据类型和 Profile ARN 要求。New API 的 `convertRequest` 无法读取每个账号的凭据，而 `signRequest` 无法修改正文，因此不能自动把登录返回的每账号 ARN 放进推理请求。可在 `profileArn` 配置真实 ARN；不同 ARN 的账号拆分渠道。留空时，推理沿用 CPA 的 Social / IDC 兼容 ARN；模型与额度查询先尝试不带 ARN，必要时尝试渠道 ARN和区域回退。

## 支持范围

| 能力                    | 当前行为                                                                              |
| ----------------------- | ------------------------------------------------------------------------------------- |
| Claude Messages         | `/v1/messages`，流式与非流式                                                          |
| OpenAI Chat Completions | `/v1/chat/completions`，插件直接转换并保留原始 reasoning_effort                       |
| OpenAI Responses        | `/v1/responses`，通过宿主 Chat Completions 转换链                                     |
| 工具调用                | 历史配对、缺失工具定义补齐、长名称缩短/还原、交错片段按 ID 收集；参数完整并验证后输出 |
| 图片                    | 内联 base64 JPEG / PNG / GIF / WebP；不下载远程图片 URL                               |
| 推理                    | 原生 reasoning、旧模型 thinking 标签、Grok `max → xhigh`、显式关闭隐藏原生推理        |
| 历史推理                | 保留唯一且有效的签名/加密块；多块、无签名、占位签名、非法 base64 不转发               |
| 签名拒绝                | 明确的 `THINKING_SIGNATURE_INVALID` 只剥离历史 reasoning 并重试一次                   |
| 模型                    | 获取账号实时列表，分页有上限，保留上游提供的上下文信息；可用权限由上游决定            |
| 额度                    | 月度、有效试用和奖励的 Credit 窗口；不伪造美元余额                                    |
| Token 用量              | 优先保留上游输入、输出和缓存 Token 数；缺失时估算                                     |

## 已知限制

- Kiro 非公开接口可能变化。本版本通过模拟上游和官方宿主运行时验证，**未使用真实 Kiro 账号验证登录、推理或历史签名接受情况**。
- `max_tokens`、temperature、top_p、top_k、stop_sequences、tool_choice 和结构化输出约束没有可靠的 Kiro 对等控制，当前不会强制执行。助手末尾 prefill 会移除。Responses 的存储、后台任务、多模态扩展不由本插件实现。
- 流式工具参数会缓冲至完整；响应状态最多约 4 MiB 字符、128 个工具调用。超限或损坏的工具参数会报错。
- 只有 Claude Messages 的签名历史可以原样传入原生 reasoning union；OpenAI 转换链不保证保留签名。关闭 thinking 时不会把原生推理当作答案显示。
- rc.50 / rc.51 的模型/额度管理请求仅对 HTTP 401 自动刷新；Kiro 若用 HTTP 403 表示 Token 失效，插件显示认证错误，不进行区域重试。等待宿主刷新、通过正常请求触发刷新，或重新登录后再查询。正常推理请求可通过 `credentialRejected` 识别此类 403。
- 不包含 CPA 的管理网页、二进制 RPC、账号冷却调度，也暂未移植 external_idp / Azure Entra 登录。账号调度、限流、刷新锁和持久化使用 New API 自身机制。

## 开发与验证

```sh
npm ci
npm run check
new-api plugin lint plugin.js
new-api plugin test plugin.js --fixture test/host-fixture.json
bash scripts/test-host.sh /path/to/new-api-v1.0.0-rc.50
```

Node.js 22+；只有构建/测试需要 Node，部署仅需 New API。`npm run build` 使用 esbuild 生成单文件 ES 模块，无运行时 npm 依赖；插件不使用 Node API、全局 fetch、环境变量或共享账号状态。

宿主测试覆盖实际 MoeJS 返回值、宿主请求转换、AWS 帧解码和最终客户端协议/用量。CI 按提交和 SHA-256 固定三个宿主版本，在 Linux 执行宿主测试；协议和认证测试还在 macOS 与 Windows 上执行。使用模拟凭据和上游响应。

MIT 许可与上游归属见 [LICENSE](LICENSE) 和 [THIRD_PARTY_NOTICES](THIRD_PARTY_NOTICES)。本仓库不打包 New API 服务端源码，宿主遵循其自身许可。

## 审核记录

2026-11-17：参考 `kiro.rs` 的 `c37fe5a` / [#171](https://github.com/ZyphrZero/kiro.rs/pull/171)，新增 `kiro.dev` 默认路由与 AWS 域名回退。New API 的首次模型查询直接使用渠道 Base URL，因此以 `management` 为渠道基址，推理及签名拒绝重试显式指定配套 `runtime` URL；宿主测试覆盖首次模型请求、分页、额度、两套域名和两个区域。`models: null` 可作为空分页继续处理，最终没有模型仍报错。未使用真实账号验证新域名。

2026-11-15：参考仓库 `ZyphrZero/kiro.rs` 默认分支与 v0.9.9 (`7dfb2c21dea5d2fa3618fdd603279d7fcef89074`) 完全一致，无新增上游逻辑需要同步。移植审核发现并修复：Chat effort 被宿主预算转换降级、GPT `none` 未发送原生字段、缓存写入计数遗漏、部分用量误置零、IDC 导入类型误匹配、AWS 错误/空流误报成功、重复工具 ID 导致未回答调用残留。新增完整宿主转换链测试，并保留上述真实账号和宿主能力边界。CodeGraph 索引仅用于本地开发，`.codegraph/` 已加入 `.gitignore`。
