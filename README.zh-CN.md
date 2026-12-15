# AntAPI CLI

[English](README.md) | [简体中文](README.zh-CN.md)

AntAPI 官方本地客户端，供终端用户和自动化脚本使用。平台 AK 与 USD 余额沿用 Gateway 合同，不访问 Core 私有接口、数据库或 Own API 内网。

## 当前状态

已实现 WHOIS 单域名查询、TLD 覆盖列表与异步批量任务（`whois`）、DNS 记录查询、批量解析与邮件安全体检（`dns`）、SSL/TLS 证书检查、多 IP 边缘一致性检测与批量检测（`ssl`）、IP 与 ASN 情报查询及批量查询（`ip`）、复合域名综合情报与风险画像（`domain`）、网页搜索与抓取（`web`）、文档 OCR（`ocr`）、语音转文字（`asr`）、文字转语音（`tts`）、帮助、版本和固定源码候选制品构建。开发构建显示 `dev`；未实现登录或自动重试。

## 首次使用

运行 `antapi setup` 查看适合当前平台的隐藏输入步骤，在 Console 创建项目 Key，完成本机配置后运行 `antapi doctor` 检查。官方服务无需先创建配置文件或填写 Gateway 地址。

```bash
antapi setup
antapi doctor
antapi whois tlds --json
```

`setup` 只显示引导，不读取或保存 Key。`doctor` 只检查本地配置，不显示密钥、不请求网络；脚本可使用 `doctor --json`。本地检查成功不代表远端 Key 权限或服务已验证。隐藏输入配置只作用于当前终端，新终端需重复配置或使用密钥管理工具。最后一条 TLD 命令由用户决定运行，执行免费鉴权请求；付费域名查询前应先查看价格。

## 使用

```bash
antapi --help
antapi version --json
antapi whois lookup example.com --json
antapi whois lookup 例子.中国 --json
antapi whois tlds --json
antapi whois batch create example.com example.net --webhook-url https://hooks.example.com/whois --idempotency-key wb-001 --json
antapi whois batch status <job-id> --json
antapi whois batch results <job-id> --limit 100 --json
antapi whois batch cancel <job-id> --json
antapi dns lookup example.com --json
antapi dns lookup example.com --types A,AAAA,MX,TXT --compare-resolvers --json
antapi dns batch example.com antapi.dev --types A,MX --json
antapi dns email-security example.com --dkim-selectors google,selector1 --analyze-spf --json
antapi ssl inspect example.com --json
antapi ssl inspect example.com --port 8443 --include-pem --check-all-ips --json
antapi ssl batch example.com antapi.dev --json
antapi ip lookup 1.1.1.1 --include-ptr --json
antapi ip batch 1.1.1.1 8.8.8.8 2606:4700:4700::1111 --json
antapi domain profile antapi.dev --check-all-ips --json
antapi web search "antapi docs" --count 5 --need-content --json
antapi web fetch https://antapi.dev --json
antapi ocr recognize ./document.pdf --purpose text_recognition --json
antapi asr transcribe ./recording.wav --json
antapi tts synthesize --text "Hello AntAPI" --voice stella --output ./speech.wav --json
```

官方服务只需在本机私下配置 `ANTAPI_API_KEY`。CLI 默认使用 `https://api.antapi.dev`，无需先创建配置文件。

`--config PATH`、`--profile NAME`、`--gateway-url ORIGIN`、`--core-url ORIGIN` 为非敏感配置覆盖，放在产品子命令（`whois`、`dns`、`ssl`、`web`、`ocr`、`asr`、`tts`）之前。AK 不接受命令参数；通过私密运行环境注入 `ANTAPI_API_KEY`，不要把真实值放入 shell 历史。

各命令仅访问 Gateway 公开路径（`/whois/v1/domains/{domain}`、`/whois/v1/tlds`、`/dns/v1/lookup`、`/dns/v1/email-security`、`/ssl/v1/inspect`、`/web/v1/search`、`/web/v1/fetch`、`/ocr/v1/recognize`、`/asr/v1/transcribe`、`/tts/v1/synthesize`），不调用 Core。付费 POST 命令支持可选 `--idempotency-key`，绝不自动换键重提。`core_url` 仅保留集中配置位置供后续公开 Catalog 兼容核验；不会向 Core 发送 AK。

`dns lookup` 可加 `--compare-resolvers` 比较公共解析器的结果，忽略 TTL 差异。`dns email-security` 可加 `--analyze-spf` 静态追踪 SPF 的 include 和 redirect 依赖。两项默认关闭。

`dns lookup` 默认查询全部八类记录，`--types` 可指定逗号分隔的 `A,AAAA,CNAME,MX,TXT,NS,SOA,CAA` 子集。`dns email-security` 检查邮件认证与传输相关的 DNS 配置，`--dkim-selectors` 可传入最多五个不同的选择器；列表忽略大小写并去重。DNS 记录名支持下划线，如 `_acme-challenge.example.com`，拒绝 IP 和私有/受限后缀。两个命令均为付费 API 调用，保留公开响应及凭证元数据，支持 `--json` 与 `--idempotency-key`。明确的 NXDOMAIN 结论属于成功计费查询，价格与重试规则以正式 API Reference 为准。

`ssl inspect` 默认对 `443` 端口发起只读 TLS 握手检查，返回证书链详情、剩余过期天数、系统根信任校验、TLS 版本、加密套件与 A–F 安全评级。`--port` 可选白名单内的标准 TLS 端口（`443`、`8443`、`465`、`993`、`995`、`636`、`853`）；在读取配置与联网前即拒绝 IP 字面量与私有/保留后缀，支持 `--json` 与 `--idempotency-key`。

域名支持 Unicode/Punycode 与 IDNA 的 Unicode 点分隔符（`。`、`．`、`｡`）；请求保留原始 Unicode 输入，由公开 API 执行完整 IDNA 和产品域名校验。CLI 检查裸域名结构与输入安全；拒绝协议、路径、空 label、空格、控制字符、端口、百分号和 query 等不安全输入。Help、Version 和参数错误先于配置、凭据与网络。

## 配置和凭据

可选的 Profile 配置默认在 `$HOME/.antapi/config.json`（Windows 为 `%USERPROFILE%\.antapi\config.json`），不受 `XDG_CONFIG_HOME` 影响。`--config` 可覆盖路径；文件凭据从所选配置同目录的 `credentials.json` 读取。以下为本地开发配置示例：

```json
{
  "default_profile": "local",
  "profiles": {
    "local": {
      "gateway_url": "http://127.0.0.1:9000",
      "core_url": "http://127.0.0.1:9001",
      "development": true,
      "timeout_seconds": 30
    }
  }
}
```

官方 Gateway 固定为 `https://api.antapi.dev`；仅在选择其他环境时使用 `--gateway-url` 或 Profile 覆盖。显式配置文件缺失、损坏或 Profile 不存在仍报错。HTTP 仅在显式 `development: true` 且 hostname 为 localhost 或 loopback IP 时允许。Origin 必须有 hostname，显式端口范围为 1–65535，不含用户信息、路径（单独 `/` 可用）、query 或 fragment。请求不跟随重定向，超时支持配置 1–240 秒（默认 WHOIS/DNS 30 秒、Web 40 秒、OCR/ASR/TTS 240 秒）；JSON 响应上限 DNS 为 512 KiB、WHOIS 为 1 MiB、Web/OCR/ASR 为 4 MiB，TTS 将 WAV 原子写入 `--output`（最大约 82.4 MiB）并在 stdout 输出元数据 JSON；收费与免费请求均不自动重试；Transport 显式限制为 HTTP/1 并禁用连接复用，避免 HTTP/2 REFUSED_STREAM 等透明重发。超时或断开不能推断未执行，需从 Console 检查平台记录。

`ANTAPI_API_KEY` 优先于配置文件同目录的 `credentials.json`；凭据文件必须为常规文件且权限精确为 `0600`，不接受符号链接。格式如下，示例占位符必须替换为本人授权的 AK，文件不得提交：

```json
{"profiles":{"local":{"api_key":"<platform-ak>"}}}
```

Windows 不支持此 POSIX 文件权限合同，因此必须使用环境凭据。配置与凭据解析均集中在 `internal/app/config.go`，不记录任何配置值或响应正文。

## 输出协议

`--json` 的 stdout 只输出一个 JSON 对象；目前省略 `--json` 时也输出同样结构。成功必须同时满足 HTTP 2xx 与平台 `code: 0`（`tts synthesize` 为二进制 `audio/wav`）：

```json
{"code":0,"data":{"domain":{"queried":"example.com"},"registration":{"registered":true}},"metadata":{"http_status":200,"request_id":"req-123","receipt_id":"123","debit_atoms":"1000000"}}
```

`data` 保留公开 API 结果（`tts synthesize` 为 `{output, bytes, content_type}`）；平台 ID、`*_id`/`*_ids` 与 `*_atoms` 均使用字符串，避免精度损失。metadata 仅提取允许的 Request ID、Receipt ID、USD 扣费 atoms（`X-AntAPI-Debit-Atoms`，兼容旧 `X-AntAPI-Credits-Debit-Atoms`），缺失时省略；CLI 不计算金额。不输出服务端 `error` 正文。

失败 stdout 为空，stderr 使用稳定的 `CLI_CONFIGURATION_ERROR`、`CLI_NETWORK_ERROR`、`CLI_INVALID_RESPONSE`、`CLI_PLATFORM_ERROR` 或 `CLI_EXECUTION_FAILED`，可附平台数值 `api_code` 与安全 Request ID。底层异常、原始参数和响应正文不会进入诊断。退出码：0 成功；1 配置、网络或平台错误；2 参数错误。

## 开发与候选制品

依赖 Go 1.27.2、Make；发布构建还需要 Git、Bash 与 Python 3.9+。使用 `urfave/cli/v3`，不导入服务端私有 Go 包。用户可见文案集中在 `internal/i18n/`；注释和工程文档使用中文，默认 README 使用英文并提供中文版。

```bash
make verify
make build
bash scripts/build-release.sh v0.1.0 <40位源码commit> /absolute/path/outside-checkout/candidate
```

`make verify` 执行格式、测试（含本地 HTTP 服务与真实跨平台构建 fixture）、vet 和编译。`go test -short ./...` 仅跳过耗时的五目标跨编译测试。测试不访问生产 API，不创建真实仓库提交；发布测试只在临时 fixture 初始化 Git。

构建器要求当前 HEAD 为目标 40 位小写 SHA、tracked 文件干净、版本为规范 `vX.Y.Z`，输出目录位于 checkout 之外。构建使用该 commit 的 `git archive`，未跟踪文件无法混入；固定 `CGO_ENABLED=0`、Go 1.27.2、`-trimpath` 与 commit UTC 时间，编译信息注入 `main.version`、`main.commit`、`main.builtAt`。不发布 tag/Release。

目标为 darwin/linux 的 amd64/arm64 与 windows/amd64：

```text
candidate/
  antapi_v0.1.0_darwin_amd64.tar.gz
  antapi_v0.1.0_darwin_arm64.tar.gz
  antapi_v0.1.0_linux_amd64.tar.gz
  antapi_v0.1.0_linux_arm64.tar.gz
  antapi_v0.1.0_windows_amd64.zip
  SHA256SUMS
  manifest.json
```

Tar 根成员为 `antapi`，ZIP 根成员为 `antapi.exe`。`SHA256SUMS` 包含五个 archive 摘要；manifest 包含 `schema_version`、`version`、`commit`、`built_at`、`go_version` 与 `artifacts:[{name,sha256,os,arch}]`。再次运行相同输入只核验并复用既有附件，不重新编译；任何摘要、输入或文件集合冲突均拒绝。协调发布直接使用此 candidate，发布阶段不得重建。

## 版本发布

API 和 CLI 使用独立版本。发布归档固定源码 commit 与校验和。

`CI` 工作流（`.github/workflows/ci.yml`）在 push、PR 和手动触发时执行验证。`Release` 工作流（`.github/workflows/release.yml`）在推送规范 `vX.Y.Z` tag 或手动 `workflow_dispatch` 时触发：校验固定源码 commit 后复用 `scripts/build-release.sh` 构建五平台候选制品、上传为 Workflow Artifact，并创建不可覆盖已有版本的 GitHub Release（附 `SHA256SUMS` 与 `manifest.json`，手动触发时可关闭 `publish` 仅生成候选制品）。CLI 支持的 API 产品在 `supported-apis.json` 中声明；配置 `ANTAPI_SYNC_TOKEN` Secret 后，发版完成会自动向 `antapi-dev/antapi` 派发 `cli-release-published` 事件，自动同步 Core API `client_releases` 配置并更新 Admin、Console 与 Site。
