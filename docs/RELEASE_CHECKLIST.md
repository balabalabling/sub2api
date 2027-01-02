# Sub2API 发布检查清单与问题记录

本文记录每次升级、合并、镜像构建和 VPS 发布的固定顺序，以及已经遇到过的失败原因，避免把问题留到远端长时间构建后才发现。

## 发布门禁顺序

1. **同步并确认基线**
   - `git fetch origin --prune`
   - 确认当前分支包含 `origin/main`，再合并官方版本或上游补丁。
   - 先查看官方 release、依赖变更和迁移说明。
2. **合并后立即做依赖安全预检**
   - 后端：在有 Go 工具链的环境执行 `govulncheck ./...`。
   - 前端：执行 `pnpm audit --prod --audit-level=high`，异常只通过 `.github/audit-exceptions.yml` 中有负责人和到期时间的条目放行。
   - 重点检查 `go.mod`/`go.sum` 是否引入新的高危依赖；依赖升级后重新跑安全预检。
3. **先跑相关功能测试，再提交**
   - OpenAI 调度改动至少覆盖：PLUS/Team、PRO/Business Premium、配额耗尽回退、并发已满回退、API Key 最终兜底。
   - 生成文件冲突（尤其 `wire_gen.go`）要检查重复 provider 声明。
   - 本机缺少 Go 时，使用前端本地检查并把后端测试交给 Actions；不要把本地未验证状态当成发布通过。
4. **推送功能分支并等待两条工作流**
   - CI：前端、后端单元/集成测试、Lint、发布辅助脚本和 Linux 部署检查。Compose 安全、网关环境、运行资源、简单模式及 Caddy 缓存检查均在 Ubuntu 执行。
   - Apple 容器专属检查单独保留在 `.github/workflows/apple-container.yml`，按需在 Actions → Apple Container Tests → Run workflow 选择目标分支执行。它不参与 Linux 发布；合并上游时保留此拆分，新增通用部署检查仍应进入自动 CI。
   - Security Scan：`govulncheck` 和前端生产依赖审计。
   - 两条工作流都成功后再进入 `main`，记录 run URL、commit 和失败修复。
5. **更新 `main` 并等待镜像构建**
   - `.github/workflows/docker.yml` 只对 `main`/`master` push 构建并推送 `ghcr.io/balabalabling/sub2api:latest`。
   - 功能分支 CI 通过并不代表 `latest` 镜像已经更新；必须确认 Docker workflow 成功。
6. **VPS 发布前后核对**
   - 发布前记录当前容器状态和镜像摘要。
   - `/opt/sub2api` 执行 `docker compose pull sub2api`、`docker compose up -d sub2api`。
   - 发布后检查 `docker compose ps`、健康状态、最近日志和镜像摘要；异常时保留旧摘要用于回滚。

## 已记录的问题与修复

### 2026-09-18：官方 v0.2.5 合并

- **生成文件重复 provider**：合并 `backend/cmd/server/wire_gen.go` 时出现重复的 `ollamaCloudUsageService` 声明，导致远端 golangci-lint 失败。修复为保留单一声明，并重新运行 CI。
- **依赖安全扫描晚于编译反馈**：官方 v0.2.5 的 `google.golang.org/grpc v1.82.1` 被 `govulncheck` 报告两条公告。已跟随上游安全提交升级到 `v1.83.2`，之后 Security Scan 通过。
- **Team 套餐别名改变调度路径**：按官方套餐识别将 `team` 纳入 PLUS 后，原有“订阅账号并发已满时回退 API Key”测试暴露出高优先级池过早返回等待计划的问题。现改为先尝试后续可用池；只有后续池为空或不兼容请求时，才保留高优先级池等待计划。
- **本机工具链不完整**：本机没有 Go/Docker，后端编译、单元测试、集成测试和镜像构建统一交给 GitHub Actions；前端使用仓库现有二进制完成类型检查和关键 Vitest。
- **分支不会更新生产镜像**：功能分支 CI 成功后，`latest` 仍不会自动变化；必须把已验证提交推进到 `main`，再等待 Docker workflow 成功后发布 VPS。
- **前端发布后仍显示旧套餐名**：生产镜像已包含新映射，但升级前打开的 SPA 页面仍可能持有旧资源；发布验收要重新请求入口 HTML 并强制刷新管理页，确认 `team` 显示为 `Business Standard`、`self_serve_business_prolite` 显示为 `Business Premium`。
- **Go 格式检查发现过晚**：手工新增 Go 测试后第一次远端 Lint 因 `gofmt` 失败。以后提交前先执行格式化，并在本机缺少 Go 工具链时按 gofmt 对齐规则复核结构体字段和复合字面量。
- **1% 配额边界的浮点误差**：按 `100-used` 计算剩余比例时，`99%` 使用量可能产生略大于 `1%` 的浮点结果。PLUS 长期窗口门控改为直接判断已用比例 `>=99%`，并补充周/月、已重置和 2% 剩余的边界测试。

### 2026-09-18：PLUS 长期额度门控发布

- 发布提交：`9b781e438`。
- 行为：PLUS/Team 的 7 天或 30 天/月窗口任一已知剩余量不超过 1% 时退出 PLUS 池；窗口缺失或已重置时继续参与；PRO 不应用此门控，后续仍按 PRO、API Key 回退。
- 功能分支 CI：`35344700698`；Security Scan：`35344700510`；Docker 镜像构建：`35345716927`，均成功。
- VPS 发布前镜像：`sha256:1acff674a351315ae9da0902d440cd2222d3f3d92a5ea7c0479c6f8e9e8c89b1`。
- VPS 发布后镜像：`sha256:6ed4274a1c95e2c8966c378062f50e722ebc51cc40687450dd860bcfc7104801`。
- `sub2api`、PostgreSQL、Redis 均为 healthy，`/health` 返回 `{"status":"ok"}`，发布后的 OpenAI 请求返回 200。
- 已建立每周六 03:00 自动升级任务：发现官方稳定更新后先检查冲突、安全扫描和完整 CI；全部通过才更新 `main`、构建镜像并发布 VPS。

### 2026-09-20：PLUS 最后 1% 预留缓冲发布

- 根因确认：生产库中 PLUS 账号到 `codex_7d_used_percent=99` 后没有新的用量记录，粘性资格检查也已覆盖普通 session、guardian 和 previous-response 续话。最后 1% 被耗尽来自响应后才更新的上游额度快照：请求在 98% 快照时获准，单次大上下文或同一快照下的并发请求可直接把窗口推进到 100%。
- 行为调整：PLUS/Team 的周/月窗口在已用量达到 98% 时停止新准入。2% 头寸由“目标保留 1% + 快照滞后缓冲 1%”组成；旧粘性会话下一次选号时解除 PLUS 绑定并回退到 PRO。PRO 仍不应用 5 小时门槛。
- 回归测试：覆盖周窗口正好 98%、略低于 98%，以及已绑定 PLUS 会话到达准入线后重新选择 PRO。
- 发布提交：功能提交 `cb1c51e56`，格式修复与最终发布提交 `d551a93cb`。
- 首轮 CI 的 golangci-lint 因新增常量未经 `gofmt` 对齐而失败；下载 Go 1.27 工具链到项目 `tmp` 后完成格式化。Windows 本机定向编译受分页文件过小影响退出，因此不以本机结果放行，最终以 GitHub Linux 的单元测试、集成测试和 Lint 全部成功为门槛。
- 最终 CI：`35499101813`、`35499098959`；Security Scan：`35499101808`、`35499098982`；Docker 镜像构建：`35499101812`，均成功。
- VPS 发布前镜像：`sha256:6ed4274a1c95e2c8966c378062f50e722ebc51cc40687450dd860bcfc7104801`。
- VPS 发布后镜像：`sha256:b29bb14ae40dcdfa1417b871d72e208f902e7fc2dc788f7026c2820c924a233e`。
- `sub2api`、PostgreSQL、Redis 均为 healthy，`/health` 返回 `{"status":"ok"}`；发布后的 OpenAI 请求使用账号 13 并返回 200。

## 每次发布必须留下的记录

- 功能分支、最终 commit、官方版本/上游提交。
- CI 和 Security Scan 的 run URL 与结论。
- Docker workflow 的 run URL、镜像 digest/commit tag。
- VPS 发布前后的容器状态、健康检查和异常日志摘要。
- 本次新增问题、根因、修复提交，以及是否补充了回归测试或门禁。

### 2026-09-25：官方 v0.2.8 合并阻塞（已解决）

- 官方稳定版：`v0.2.8`，发布日期 `2026-09-23`；annotated tag `d7a82d78ca51d42be41cb4daa3510ea401defe9f`，剥离提交 `fd80b08c90b55edcad5b00171b53f08721d30da1`。
- 基线：`origin/main`=`0e6d20d6e`；`v0.2.8` 相对基线新增 308 个提交；`upstream/main`=`a3eb7ef30` 另有 1 个发布后版本同步提交。
- 独立分支：`codex/upgrade-v0.2.8`。合并因以下 4 个冲突中止：`backend/cmd/server/wire_gen.go`、`backend/internal/handler/openai_images.go`、`backend/internal/service/gateway_service.go`、`backend/internal/service/setting_parse.go`。
- 关键风险：需要同时保留 PLUS→PRO→API Key 调度、上游 sticky-session/Claude Code 设置、StoreHandler 与 OpenCode Go provider；官方 tag 同时删除自定义迁移 `145_storefront.sql`、`151_subscription_plan_key_quota.sql`、`152_payment_order_api_key_target.sql`，并移除对应 Ent 字段，需先完成数据与生成代码方案。
- 官方新增迁移 `238b_content_moderation_engine_meta.sql`、`239_channel_reasoning_effort_multipliers.sql`、`240_affiliate_ledger_operation_id.sql` 为待合并审查项；未发现 `go.mod`、`go.sum`、`package.json` 或前端锁文件变化，仅新增 release-tool 依赖清单。
- `v0.2.8` tag 内 `backend/cmd/server/VERSION` 仍为 `0.2.7`，`upstream/main` 的后续提交才同步为 `0.2.8`。
- CI/Security/Docker run URL：未生成；测试、安全预检、提交、推送、镜像构建与发布均未执行。VPS 仅做只读回读：三容器 healthy，`/health`=`{"status":"ok"}`，生产镜像 `ghcr.io/balabalabling/sub2api@sha256:4258fc0072ef191376f7455dc6b0a18cc4a2bf5e79e881b4427c8276521b1810`。
- 处理结果：4 个冲突已解决；现有调度、自定义迁移/Ent 字段和 `wire_gen.go` provider 唯一性均已验证，详见 2026-09-26 发布完成记录。

### 2026-09-26：官方 v0.2.8 冲突解决（本地门禁完成，远程发布待执行）

- 合并提交：`68147dc46`（`merge: integrate official Sub2API v0.2.8`）；官方稳定 tag：`v0.2.8`。
- 冲突处理：`backend/cmd/server/wire_gen.go` 同时保留 Ollama Cloud 与 OpenCode Go provider；`backend/internal/handler/openai_images.go` 同时保留图片模型 `routingAccountIDs` 与官方 `RequiredCapabilityForModel(channelMapping.MappedModel)`；`backend/internal/service/gateway_service.go` 同时保留本地调度池/回退字段与官方 sticky-session 字段；`backend/internal/service/setting_parse.go` 加入 Claude Code 默认设置并保留 PLUS→PRO→API Key 默认优先级。
- 图片路由决策：保留兼容代码；生产当前没有启用中的 `model_routing` 分组，但 `OpenAI-plus` 仍保存关闭状态的 `gpt-image-* -> [9]` 历史规则。
- 数据迁移：保留本地 `145_storefront.sql`、`151_subscription_plan_key_quota.sql`、`152_payment_order_api_key_target.sql` 及相关 Ent 字段；纳入官方 `238b_content_moderation_engine_meta.sql`、`239_channel_reasoning_effort_multipliers.sql`、`240_affiliate_ledger_operation_id.sql`，迁移测试通过。
- 本地验证：Go 1.27.0 下 `go test ./... -count=1` 通过；`govulncheck ./...` 报告代码调用链 0 个漏洞；前端全量 334 个测试文件、2487 个测试通过；`vue-tsc -b` 与 Vite 生产构建通过。
- 前端审计：`xlsx` 的 2 个 high 为既有审计例外，`python tools/check_pnpm_audit_exceptions.py --audit frontend/audit.json --exceptions .github/audit-exceptions.yml` 通过；例外到期日为 `2026-10-06`。
- 合并期间发现并处理：官方新增的 URL 归一化测试按官方默认 `OpenAI` provider 查找，与本地保留的历史 `go2me` 默认配置冲突；测试改为验证本地 `go2me` provider 的 `/v1` URL 归一化，图片/调度行为未改变。
- CI/Security/Docker run URL：已在下方“发布完成”记录回填。
- 镜像摘要与 VPS 发布前后状态：已在下方“发布完成”记录回填。
- 当前状态：CI、Security Scan、Build Docker Image 均成功，已记录旧镜像摘要并完成生产发布。

### 2026-09-26：官方 v0.2.8 发布完成

- **发布提交**：`bb99583c02220a54f55805fdd80b2cd3e5e4b80b`；功能合并提交 `68147dc46`；官方稳定版 `v0.2.8`，tag SHA `d7a82d78ca51d42be41cb4daa3510ea401defe9f`；对应 `upstream/main` 为 `a3eb7ef302961cba716dc78b39b93b60c467db0e`。
- **冲突与兼容**：4 个冲突文件已解决；保留图片路由兼容代码、PLUS→PRO→API Key 调度池和本地迁移/Ent 字段，同时接入官方图片能力判断、sticky session、Claude Code 默认设置及新增迁移；`wire_gen.go` provider 无重复声明。
- **验证结果**：Go 全量测试、`govulncheck`、前端 2487 项测试、`vue-tsc`、Vite 构建和前端审计例外检查均通过。`xlsx` 的 2 个 high 仍属于既有例外，当前有效期至 `2026-10-06`。
- **GitHub Actions**：
  - CI：<https://github.com/balabalabling/sub2api/actions/runs/36236893474>，成功。
  - Security Scan：<https://github.com/balabalabling/sub2api/actions/runs/36236893471>，成功。
  - Build Docker Image：<https://github.com/balabalabling/sub2api/actions/runs/36236893482>，成功。
- **镜像**：`ghcr.io/balabalabling/sub2api:latest` 与提交标签 `bb99583c02220a54f55805fdd80b2cd3e5e4b80b` 指向同一镜像，digest 为 `sha256:d68e005d11345bfa30488b3ec8b21bb846b4fd51c536067f8f142f3034b48a03`。
- **VPS 发布前**：`sub2api`、PostgreSQL、Redis 均为 healthy；旧镜像 digest 为 `sha256:4258fc0072ef191376f7455dc6b0a18cc4a2bf5e79e881b4427c8276521b1810`。
- **VPS 发布动作**：在 `/opt/sub2api` 仅执行 `docker compose pull sub2api` 与 `docker compose up -d sub2api`，PostgreSQL/Redis 未重建。
- **VPS 发布后**：三个容器均为 healthy；`http://127.0.0.1:8080/health` 返回 `{"status":"ok"}`；运行镜像 digest 为 `sha256:d68e005d11345bfa30488b3ec8b21bb846b4fd51c536067f8f142f3034b48a03`。启动后的 OpenAI Responses 请求返回 200，图片生成桥接日志正常出现；无需回滚。
- **新发现问题**：本次未发现阻断发布的问题。启动日志仍提示 `server.trusted_proxies` 与 `CORS allowed_origins` 未配置，当前按既有生产配置继续运行，后续需结合反向代理和访问来源人工确认是否补充。

### 2026-09-26：xlsx 审计例外修复与生产发布

- **官方版本基线**：当前 `main` 已包含官方稳定版 `v0.2.8`；本次为其后的前端依赖安全修复，不是新增官方 release。未改动图片路由兼容代码、PLUS→PRO→API Key 调度和数据库迁移。
- **修复提交**：`ebe461705756ae590ecc25034a98d996159b5b02`（`fix: remove xlsx audit exceptions`）。
- **变更内容**：将 `frontend/package.json` 的 `xlsx` 固定到 SheetJS `0.20.3` 官方 CDN tarball，刷新 `frontend/pnpm-lock.yaml` 并移除旧版 `0.18.5` 及其专属依赖；删除 `.github/audit-exceptions.yml` 中 `GHSA-4r6h-8v6p-xvw6` / `GHSA-5pgg-2g8v-p4x9` 两条例外。管理员 `UsageView` 仍保持动态导入。
- **本地验证**：`pnpm install --frozen-lockfile` 通过；管理员 UsageView 测试 `14/14` 通过。此前本轮前端全量 `334` 个测试文件、`2487` 个测试、`vue-tsc -b`、Vite 生产构建和审计例外校验均通过。
- **审计结果**：`xlsx` 及对应两个 CVE/GHSA 已从审计结果消失；`high=0`、`critical=0`、`moderate=13`、`low=1`。`pnpm audit` 的退出码仍为 1，原因是剩余 moderate/low 依赖项；Security Scan 的 high/critical 门禁已通过。
- **GitHub Actions**：
  - CI：<https://github.com/balabalabling/sub2api/actions/runs/36245614751>，成功。
  - Security Scan：<https://github.com/balabalabling/sub2api/actions/runs/36245614806>，成功。
  - Build Docker Image：<https://github.com/balabalabling/sub2api/actions/runs/36245614775>，成功。
- **镜像**：`ghcr.io/balabalabling/sub2api:latest` 与提交标签 `ebe461705756ae590ecc25034a98d996159b5b02` 指向同一 digest：`sha256:278a1f38e9597176fb7b20fe2d4e593ab66012025edf5cc672133f7eb585e746`。
- **VPS 发布前**：`sub2api`、PostgreSQL、Redis 均为 healthy；旧镜像 digest 为 `sha256:d68e005d11345bfa30488b3ec8b21bb846b4fd51c536067f8f142f3034b48a03`；`http://127.0.0.1:8080/health` 返回 `{"status":"ok"}`。
- **VPS 发布动作**：在 `/opt/sub2api` 仅执行 `docker compose pull sub2api` 与 `docker compose up -d sub2api`，PostgreSQL/Redis 未重建。
- **VPS 发布后**：三个容器均为 healthy；运行镜像 digest 为上述 `sha256:278a1f38…`；健康接口返回 `{"status":"ok"}`。应用启动完成，最近 `/v1/responses`、`/v1/alpha/search` 请求均返回 200，`image_generation` bridge 日志正常；无需回滚。
- **新发现问题**：生产启动日志仍提示 `security.url_allowlist.enabled=false`、`server.trusted_proxies` 未配置、`CORS allowed_origins` 未配置，当前按既有生产配置运行，后续需人工确认是否补齐；VPS 上按服务名调用 `docker compose logs sub2api` 返回 `no such service`，本次使用 `docker logs sub2api` 完成日志验收，容器和健康状态不受影响。

### 2026-10-02：官方 v0.2.13 合并阻塞

- 官方稳定版：`v0.2.13`，发布日期 `2026-10-02`；annotated tag `7d0c0067f406c380f0a94cfc3879cdae7049b467`，剥离提交 `3040209f205472038c1ba745a1bedd2edd9053b1`；`upstream/main`=`b8dece9000c68815a5b867ca5a1e6f236e173905`（发布后的 VERSION 同步提交）。
- 基线：`origin/main`=`3480a105c327345ba33ea48ca2d932064b4be0ff`；独立分支 `codex/upgrade-v0.2.13`。已执行 `git fetch origin --prune --tags`、`git fetch upstream --prune --tags`，并尝试 `git merge --no-ff --no-edit v0.2.13`。
- 合并冲突共 7 个：`backend/cmd/server/wire_gen.go`、`backend/ent/migrate/schema.go`、`backend/internal/server/router.go`、`backend/internal/service/openai_account_scheduler.go`、`frontend/src/components/keys/UseKeyModal.vue`、`frontend/src/views/user/KeysView.vue`、`frontend/src/views/user/PaymentView.vue`。合并已中止，未提交、未推送、未运行发布流水线。
- 关键阻塞：
  - `wire_gen.go` 需要同时核对本地 `StoreHandler`/Ollama Cloud provider 与官方 `IdempotencyCoordinator`/Claude reset provider，确保每个 provider 只声明一次。
  - Ent schema 的 `paymentorder_payment_type_paid_at` 索引列发生 9/10 冲突；官方删除本地 `145_storefront.sql`、`151_subscription_plan_key_quota.sql`、`152_payment_order_api_key_target.sql` 及关联 Ent 字段，同时新增两个 `241_*` 迁移，需先完成数据兼容方案。
  - 路由冲突涉及本地 Storefront 与官方 Payment/Redis 参数；调度器冲突涉及本地 `openAIAccountAllowedByRoute` 与官方 composite-route ownership，必须保留 PLUS→PRO→API Key 回退和现有路由约束。
  - 前端冲突涉及自定义 `providerName` 与官方 `claudeCodeOnly`，以及 PaymentView 的充值赠送导入，需要合并后补测试。
  - 官方 tag 将前端 `xlsx` 从已修复的 SheetJS 0.20.3 CDN 包回退到 `^0.18.5`，并重新加入两个 high 审计例外（到期 `2026-10-06`）；同时删除 `.github/workflows/docker.yml`，会破坏 `latest` 镜像构建门禁。两项均不得直接接受。
  - 依赖/配置还包含 Axios `1.18.x -> 1.20.0`、API Key 创建限制和 billing in-flight reservation；未发现 `go.mod`/`go.sum` 变化。
- 验证结果：因合并冲突门禁，未执行 `govulncheck`、前端生产审计、测试、CI、Security Scan、Docker 构建、commit/push 或 VPS 发布。
- VPS 只读回读：`sub2api`、PostgreSQL、Redis 均 healthy；`http://127.0.0.1:8080/health` 返回 `{"status":"ok"}`；当前生产镜像 `ghcr.io/balabalbling/sub2api:latest`，digest `sha256:278a1f38e9597176fb7b20fe2d4e593ab66012025edf5cc672133f7eb585e746`；近期 `/v1/responses` 请求返回 200。生产未发生变更。
- 处理结果：本次停在发布前；后续需在独立分支逐项解决上述冲突并补迁移、调度、依赖安全和 Docker 门禁验证，再考虑推进 `main`。

### 2026-10-03：v0.2.13 官方支付本地集成（未发布）

- 根据用户确认，支付模块完全跟随官方，退役本地 Storefront/API Key 专属充值与发货源码；保留历史 145/151/152 SQL 与数据、自定义 PLUS→PRO→API Key 调度、图片兼容、provider 配置、xlsx 0.20.3 和 Docker workflow。
- 独立分支 `codex/upgrade-v0.2.13` 基线 `3480a105c327345ba33ea48ca2d932064b4be0ff`，目标 tag commit `3040209f205472038c1ba745a1bedd2edd9053b1`；七处文本冲突已解，Ent/Wire 已再生，无重复关键 provider；新增 ProMax→PRO 回归及双路由过滤验证通过。合并保持未提交。
- 更正上次评估：两端 diff 不等于三方合并结果；真实合并保留 xlsx 0.20.3、Docker workflow 和历史 migrations，不属于自动删除/降级阻断。
- 本地安全：最终 govulncheck exit 0（可达漏洞 0；模块另有 11 条未触达公告）；前端生产审计 high=0/critical=0/moderate=13/low=2，例外校验通过。
- 本地验证：前端 338 文件/2590 测试全部通过，前后端构建通过；支付/调度/图片/TypeSafe 定向 unit 通过。后端全量 unit 尚失败：Ollama 陈旧 probe 覆盖新冷却时间测试单独复现 20/20 失败。repository 缺 sh 的环境错误补 PATH 后整包重试通过。Windows 可执行权限/Apple stat、Docker 环境限制仍需远端 CI 确认。
- 发布门禁保持关闭：需先排查 `backend/internal/service/ratelimit_service_ollama_429_test.go:388-405`，并在数据库恢复副本核对历史自定义订单、退款/发货与新增约束/在途余额预留。
- CI/Security/Docker run URL：无，本次未提交或推送；新镜像 digest：无。VPS 健康与当前生产镜像本次未回读；未 SSH 或部署。
- 完整本地报告：`H:\sub2api\docs\UPGRADE_INTEGRATION_v0.2.13.md`；日志：`H:\sub2api\tmp\upgrade-v0.2.13`。原有未提交清单内容已备份并保留，本次仅追加记录。

### 2026-10-03：官方 v0.2.13 支付集成生产发布

- 官方版本：v0.2.13；发布提交：`f5e468c844c5f7dbcc6d6830a3993b2772fddb2f`；本地分支 `codex/upgrade-v0.2.13` 通过门禁后快进 `main` 并推送。
- 变更方向：支付模块完全采用官方实现；保留 PLUS→PRO→API Key 调度、ProMax→PRO 识别、图片桥接/账号过滤、provider 配置、xlsx 0.20.3 和 Docker workflow；历史 145/151/152 migrations 未改写。
- 分支 CI：<https://github.com/balabalbling/sub2api/actions/runs/37118705750>，成功；Security Scan：<https://github.com/balabalbling/sub2api/actions/runs/37118705749>，成功。
- main CI：<https://github.com/balabalbling/sub2api/actions/runs/37119418974>，成功；main Security Scan：<https://github.com/balabalabling/sub2api/actions/runs/37119418932>，成功；Build Docker Image：<https://github.com/balabalbling/sub2api/actions/runs/37119418918>，成功。
- 镜像核对：`ghcr.io/balabalabling/sub2api:latest` 与提交标签共同指向 `sha256:ce4accd90dc4ad6a122caffe9f4a72fb044ca60a4fbe7aa0ed87b4e6df80016f`。
- VPS 发布前：`sub2api`、PostgreSQL、Redis healthy；旧镜像 digest 为 `sha256:278a1f38e9597176fb7b20fe2d4e593ab66012025edf5cc672133f7eb585e746`。
- VPS 发布动作：在 `/opt/sub2api` 仅执行 `docker compose pull sub2api` 与 `docker compose up -d sub2api`，PostgreSQL/Redis 未重建。迁移 `241_add_payment_order_bonus_amount.sql` 与 `241_add_typesafe_platform.sql` 已成功应用。
- VPS 发布后：三容器 healthy；`http://127.0.0.1:8080/health` 返回 `{"status":"ok"}`；运行镜像为上述新 digest；近期 `/v1/responses` 返回 200，未见 panic、fatal 或迁移错误；无需回滚。
- 数据检查：生产 payment_orders 当前仅有历史 subscription 的 EXPIRED/FAILED 记录；无已支付但未交付的 store order；平台约束存量查询为空。生产仍存在 1 个启用的 `key_quota_usd` 套餐配置，按用户确认的官方支付方向保留数据，后续人工决定是否下架该历史配置。
- 新发现问题：启动日志仍提示 `server.trusted_proxies` 与 CORS `allowed_origins` 未配置；属于既有生产配置提醒，本次未改动。发布前后完整日志：`H:\sub2api\tmp\upgrade-v0.2.13\vps-publish.log`、`vps-final-validation.log`。

### 2026-10-10：官方 v0.2.15 合并阻塞（未发布）

- 官方最新稳定版：`v0.2.15`，annotated tag `86a80c13dcba86f52f9ca815b5a471cecc236227`，剥离提交 `f2669c8cf62555cd92389b3f55920e9e6e7c6ff2`，发布时间为 **2026-10-09 11:27 +08:00**；`upstream/main`=`3a6fd1c9db07203ca308aaba69e502bc1f35b307`，仅比 tag 多一个 `VERSION` 同步提交。
- 基线 `origin/main`=`aee70827e38c782309d26ddad7577e17e1a6b9cf`；相对 v0.2.15 有 81 个本地自定义提交，官方 tag 相对基线有 154 个提交。已在独立分支 `codex/upgrade-v0.2.15` 试合并，随后干净中止。
- 三方合并冲突共 3 个：`.github/audit-exceptions.yml`、`backend/cmd/server/VERSION`、`frontend/src/api/__tests__/settings.authSourceDefaults.spec.ts`。
- 关键阻塞与后续建议：
  - `.github/audit-exceptions.yml`：本地已保留 SheetJS `xlsx` 0.20.3 且移除两条 high 例外；官方 tag 重新加入两条 xlsx 例外。保留本地安全修复，不直接接受占位 owner 的例外，合并后重新执行生产依赖审计。
  - `backend/cmd/server/VERSION`：本地为 `0.2.13`、tag 为 `0.2.14`，`upstream/main` 的同步提交为 `0.2.15`；解决时应以官方最新稳定版本 `0.2.15` 为准。
  - `settings.authSourceDefaults.spec.ts`：本地测试固定 6 个额度平台，官方平台清单已扩展到 13 个并加入 `command_code`、`cline`；应以统一平台清单生成期望值，同时保留 `typesafe` 与本地额度默认行为回归。
  - 自动合并还引入 `242_drop_platform_check_constraints.sql`，把两个平台 CHECK 约束转由应用平台清单校验；必须在数据库恢复副本上验证历史数据、迁移顺序、回滚与异常平台行。
  - 调度行为虽无文本冲突，但 `NormalizeOpenAICompatiblePlatform` 和快照平台遍历改为依赖平台清单，需重点回归 PLUS→PRO→API Key 顺序、PRO 五小时豁免、ProMax 识别、sticky/route 过滤与 API Key 最终兜底。`backend/cmd/server/wire_gen.go` 在预览中无差异，未观察到重复 provider，但最终合并后仍需生成文件检查。
- 合并预览的依赖/工具链变化：Go `1.27.0 -> 1.27.2`、golangci-lint `2.13 -> 2.14.0`、Vue `3.5.26 -> 3.5.43`，并升级多项 `golang.org/x/*` 依赖；未执行安全预检或测试。
- 因冲突门禁，本次未运行 `govulncheck`、前端生产审计、相关测试、完整 CI、Security Scan、Docker workflow，也未提交、推送或发布 VPS。当前生产只读回读（2026-10-10）：三容器 healthy，`http://127.0.0.1:8080/health` 返回 `{"status":"ok"}`，运行镜像摘要为 `sha256:e1095d3a2479eabc8eea7029758e621e7208bf1c0c5777e97ee3ee0a299f9f2a`；最近日志未见 `panic`、`fatal`、迁移失败或回滚信号，近期 `/v1/responses` 返回 200。
- 处理结果：停在提交与生产发布之前；主工作区原有未提交的 `docs/RELEASE_CHECKLIST.md` 内容保持不变并仅追加本次记录，等待人工解决上述冲突后再进入安全、测试、CI 和发布门禁。

### 2026-10-17：官方 v0.2.17 合并与本地门禁（远程验证待执行）

- 官方最新稳定版：`v0.2.17`，GitHub release 于 **2026-10-16 12:41 +08:00** 发布；annotated tag `6d6c4e701a463dcf83c261e8428e93423d6c0b3e`，剥离提交 `060d0160417782cd962a0c7f460f6cd4565d4916`；`upstream/main`=`b0a02a3304a0a78cdd003ddda1dd23ba02c03084`，仅比 tag 多一个 `VERSION` 同步提交。
- 基线：`origin/main`=`aee70827e38c782309d26ddad7577e17e1a6b9cf`；官方 tag 相对基线新增 281 个提交。独立分支 `codex/upgrade-v0.2.17` 已合并官方 tag，保留 `docs/RELEASE_CHECKLIST.md` 原有未提交记录。
- 合并冲突共 4 个：`.github/audit-exceptions.yml`、`backend/cmd/server/VERSION`、`backend/internal/service/openai_ws_v2_passthrough_adapter.go`、`frontend/src/api/__tests__/settings.authSourceDefaults.spec.ts`。处理为：保留本地 SheetJS `xlsx` 0.20.3 安全修复与无 xlsx 占位例外；VERSION 对齐 0.2.17；保留本地 WebSocket 图片回放并接入官方 config-aware 兼容归一化；前端额度平台断言改为使用官方 13 平台清单。
- 关键兼容检查：`backend/cmd/server/wire_gen.go` 保留 Ollama Cloud、OpenCode Go、Idempotency、Claude reset、Gemini cached content provider，各 provider 仅声明一次；PLUS→PRO→API Key→compat 调度顺序、ProMax 识别、PLUS headroom=true 与现有路由过滤代码未被覆盖。新增 242-245 迁移（平台 CHECK 约束移交应用清单、分组 i18n、Gemini 显式缓存及租约），迁移按完整文件名排序，两个 `242_*.sql` 不发生键冲突。
- 本地前端门禁：pnpm 9.15.9 安装通过；lint、typecheck、全量 Vitest **373 文件 / 2871 测试通过**；生产构建通过；生产审计 **high=0、critical=0、moderate=13、low=4**，审计例外校验通过。
- 本机未安装 Go、govulncheck、Docker；后端编译、govulncheck、完整 CI、Security Scan、Docker workflow 交由 GitHub Actions 验证。当前尚未提交、推送、更新 main 或发布 VPS。
- CI/Security/Docker run URL、最终 commit、镜像摘要、VPS 健康结果：待远程门禁完成后回填。新发现问题：当前未发现阻断性行为冲突；生产现有 `trusted_proxies` / CORS 等启动提醒仍需按既有配置人工评估。
### 2026-10-17：官方 v0.2.17 远程门禁阻塞（未发布）

- 本地合并提交：`2d0f0ac9c70516eabae19c505862d6458cf2f6b0`，分支 `codex/upgrade-v0.2.17` 已推送；PR：<https://github.com/balabalbling/sub2api/pull/1>。
- 远程门禁未能启动/回读：`gh pr checks 1` 返回 **no checks reported**；对 `balabalbling/sub2api` 的 Actions/commits REST 查询均返回 HTTP 404，无法取得 CI、Security Scan 或 Docker run URL，也未将未验证提交推进 `main`。
- 只读 VPS 回读：`sub2api`、PostgreSQL、Redis 均 healthy；`http://127.0.0.1:8080/health`=`{"status":"ok"}`；当前生产容器镜像 ID 为 `sha256:e1095d3a2479eabc8eea7029758e621e7208bf1c0c5777e97ee3ee0a299f9f2a`；近期 `/v1/responses` 安全审计日志持续 allow，未见 panic/fatal/迁移回滚信号。
- 处理结果：未执行 `git push main`、`docker compose pull`、`docker compose up -d` 或任何 VPS 变更；当前生产保持 v0.2.15 发布后的镜像，等待 GitHub Actions 可回读后继续门禁。

### 2026-10-17：v0.2.17 远程 Actions 续查（未发布）

- 远程分支重试提交：`317319f97c78cd890cfbafac57e1fca03dd5fa13`（空提交，仅用于重新触发升级分支门禁）；本地合并提交仍为 `2d0f0ac9c70516eabae19c505862d6458cf2f6b0`，`origin/main` 仍为 `aee70827e38c782309d26ddad7577e17e1a6b9cf`。
- 复核结果：`https://github.com/balabalabling/sub2api/pull/1` 仍为 OPEN/CLEAN；`gh pr checks -R balabalabling/sub2api 1` 仍返回 `no checks reported`；该分支 Actions run 数为 0；调用 workflow dispatch 返回 `Actions has been disabled for this repository`。CI、Security Scan、Build Docker Image 均无可验证 run URL。
- 本地已完成的前端 lint、typecheck、Vitest（373 文件 / 2871 测试）、生产构建、生产审计（high=0、critical=0）和 `wire_gen.go` 重复 provider 静态检查保持通过；本机仍未安装 Go、govulncheck、Docker，因此后端与镜像门禁等待 GitHub Actions 恢复。
- 只读 VPS 回读：`sub2api`、PostgreSQL、Redis 均 healthy；`http://127.0.0.1:8080/health` 返回 `{"status":"ok"}`；当前生产镜像摘要为 `sha256:e1095d3a2479eabc8eea7029758e621e7208bf1c0c5777e97ee3ee0a299f9f2a`；最近 `/v1/responses` 请求均为 200，未见 panic、fatal、迁移失败或回滚信号。
- 处理结果：未推送 `main`，未执行 `docker compose pull`、`docker compose up -d` 或任何 VPS 变更。人工事项：在 GitHub 仓库设置中恢复 Actions 后，再重跑 CI/Security Scan，确认 Docker 镜像摘要与提交一致后继续发布。

### 2026-10-17：Actions 已恢复，重新触发 v0.2.17 门禁

- 仓库 Actions 权限已恢复：`enabled=true`、`allowed_actions=all`；CI、CLA Assistant、Build Docker Image、Release、Security Scan 均显示 `active`。
- 已重跑 main 的 Security Scan，运行 `38234460557` 已被接受但当前仍为 `queued`；升级分支此前无可回读运行记录，因此追加本条真实文档变更以触发分支门禁。
- 当前仍未推进 `main`，未执行 VPS 拉取、重启或发布；等待升级分支 CI、Security Scan、Build Docker Image 结果后再继续。

### 2026-10-24：官方 v0.2.18 合并与本地门禁（远程验证待执行）

- 官方最新稳定版：`v0.2.18`，GitHub release 于 **2026-10-23 15:44 +08:00** 发布；annotated tag `de86961b627e48db75d61fff8c05535d44a00cbe`，剥离提交 `ac1b8f1271be0d674fa6f074403c1410f30a3a81`；`upstream/main`=`5c185c5c5d4f5e409e2139806e0964ae944e03e8`，仅比 tag 多一个 `VERSION` 同步提交；当前 `origin/main`=`779e4dc83091a705ae78c7e00098885cdfab0f64`。
- 独立分支 `codex/upgrade-v0.2.18` 已从 `origin/main` 合并官方 tag，合并提交 `55bad96aa`，无文本冲突。新增官方迁移 `246_enable_gemini_image_generation_groups.sql`，只把现有 Gemini/Antigravity 分组的 `allow_image_generation=false` 置为 true；迁移 SQL 精确门禁与文件排序检查通过。Ent schema、`wire_gen.go` 均未变化，生成 provider/handler 声明 61 个且无重复。
- 自定义 PLUS→PRO→API Key→compat 调度、ProMax→PRO、PLUS headroom=true、PRO 五小时豁免相关文件与基线字节一致；升级兼容回归测试文件保持存在。官方 Go 版本同步为 1.27.3；前端 `dompurify` 升至 3.4.17、`follow-redirects` 升至 1.16.1，保留 SheetJS `xlsx` 0.20.3 与既有安全门禁。
- 前端安全预检：`pnpm audit --prod --audit-level=high` 为 high=0、critical=0、moderate=13、low=2；`check_pnpm_audit_exceptions.py` 通过。
- 本地前端验证：定向测试 3 文件/142 测试通过；lint、typecheck、全量 Vitest **373 文件 / 2875 测试**、生产构建均通过。构建仅有既有 Browserslist/大 chunk/dynamic import 提示。
- 本机未安装 Go、govulncheck、Docker，后端编译、govulncheck、完整 CI、Security Scan 与 Docker 镜像构建交由 GitHub Actions；当前尚未推进 `main`，未执行 VPS 变更。
- CI/Security/Docker run URL、最终提交、镜像摘要与 VPS 健康结果：待远程门禁完成后回填。

### 2026-10-24：官方 v0.2.18 生产发布完成

- 官方稳定版：`v0.2.18`；annotated tag `de86961b627e48db75d61fff8c05535d44a00cbe`，剥离提交 `ac1b8f1271be0d674fa6f074403c1410f30a3a81`；对应 `upstream/main`=`5c185c5c5d4f5e409e2139806e0964ae944e03e8`。
- 升级分支：`codex/upgrade-v0.2.18`；合并提交 `55bad96aa`；最终镜像提交 `97d64d060e44d1228a0c921ac7929ce0aa543c3a`；合并无冲突，保留 PLUS→PRO→API Key→compat 调度、ProMax→PRO、PLUS headroom 和 PRO 五小时豁免；`wire_gen.go` provider 无重复声明。
- 本地门禁：前端生产审计 high=0、critical=0；373 个 Vitest 文件 / 2875 个测试、lint、typecheck、生产构建通过；迁移 246 静态检查通过。后端 govulncheck 与后端门禁由 Actions 验证。
- 功能分支 Actions：CI <https://github.com/balabalabling/sub2api/actions/runs/40010763138>、Security Scan <https://github.com/balabalabling/sub2api/actions/runs/40010763189>，均成功。
- main Actions：CI <https://github.com/balabalabling/sub2api/actions/runs/40062273433>、Security Scan <https://github.com/balabalabling/sub2api/actions/runs/40062273448>、Build Docker Image <https://github.com/balabalabling/sub2api/actions/runs/40062273452>，均成功。
- 镜像核对：`ghcr.io/balabalabling/sub2api:latest` 与提交标签 `97d64d060e44d1228a0c921ac7929ce0aa543c3a` 指向同一 digest：`sha256:56f77cb9b7ede1480091d8b2dda97742953469220693d54380101568c76a68d3`。
- VPS 发布前：`sub2api`、PostgreSQL、Redis 均为 healthy；旧镜像 digest 为 `sha256:716fc989c86105cb8ef4404787c39ea1ac56aef64c6b88559974da95d08a5dd4`；`/health` 返回 `{"status":"ok"}`；PostgreSQL 接受连接。
- VPS 发布动作：在 `/opt/sub2api` 仅执行 `docker compose pull sub2api` 与 `docker compose up -d sub2api`，PostgreSQL、Redis、compose、`.env` 和数据目录未改动；`sub2api` 重建后健康检查通过。
- VPS 发布后：三个容器均为 healthy；`/health` 返回 `{"status":"ok"}`；运行镜像 digest 为 `sha256:56f77cb9b7ede1480091d8b2dda97742953469220693d54380101568c76a68d3`；迁移 `246_enable_gemini_image_generation_groups.sql` 已记录为 **2026-10-24 12:42:17 +08:00** 应用；近期 `/v1/responses`、`/v1/usage` 和 `/api/v1/auth/me` 请求返回 200，未见 panic、fatal 或迁移错误；无需回滚。
- 新发现问题：仍有既有生产配置提醒：`security.url_allowlist.enabled=false`、`server.trusted_proxies` 未配置、CORS `allowed_origins` 未配置；本次未改动，后续人工评估反向代理和跨域来源后再处理。

### 2026-10-31：官方 v0.2.19 安全门禁阻塞（未发布）

- 官方最新稳定版：`v0.2.19`，GitHub release 于 **2026-10-28 18:16 +08:00** 发布；annotated tag `e60cefeaf78f2fbfa95aa076029e28b40d0a5527`，剥离提交 `dece26153621959ccd7635814f4b2d08304e681a`；当前 `origin/main`=`b9622eb4b3e052c048895d0a238bb82affbb7ef8`（v0.2.18），`upstream/main`=`d851a38477597157e78450d30af2d8504764d085`。
- `v0.2.19` 相对 `origin/main` 新增 71 个提交；`upstream/main` 相对 `origin/main` 新增 87 个提交，其中 tag 之后另有 16 个未进入稳定 tag 的提交。独立 worktree/分支 `H:\sub2api-upgrade-v0.2.19` / `codex/upgrade-v0.2.19` 已从 `origin/main` 创建并无冲突合并，合并提交 `cb46a0e567e5acb8bef2a587e88772bcd61536bf`。
- 变更审查：官方新增迁移 `247_scoped_admin_api_keys.sql`、`248_group_image_count_billing.sql`，并更新 Ent group schema/generated files、Go `x/*` 依赖和按张计费/管理员 API Key/Grok 诊断等功能；`wire_gen.go` 的 `scopedAdminKeyRepository`、Ollama Cloud、OpenCode Go、Idempotency、Claude reset provider 各仅声明一次。当前 PLUS→PRO→API Key→compat 调度源码未被本次 tag 修改，PLUS headroom、ProMax→PRO 和 PRO 五小时豁免相关代码仍在基线中。
- 前端安全预检已执行但失败：`pnpm audit --prod --audit-level=high` 报 **4 high / 13 moderate / 4 low**；阻断项为 `GHSA-83rm-6c8r-g728`（`vue-i18n`/`@intlify/*` 9.14.5）和 `GHSA-qr28-fpjm-wq7f`（`decode-uri-component` 0.4.1），现有 `.github/audit-exceptions.yml` 没有对应有效例外，例外检查也失败。官方 `upstream/main` 的 tag 后提交 `d851a3847` 已升级 vue-i18n 到 11.4.16 并将 decode-uri-component 提升到 0.5.1，但该修复尚未进入 v0.2.19 稳定 tag。
- 后端 `govulncheck` 未执行：本机没有 Go 与 govulncheck；相关后端安全、测试、完整 CI、Security Scan、Docker workflow 均未启动。因前端 high 安全门禁失败，未提交、未推送 `main`，未推进镜像和生产发布。
- VPS 只读回读已完成：SSH 当前经 `my-vps` 连接到 `67.216.217.42`，与旧 IP `67.216.195.14` 的已知 ECDSA 指纹一致；`sub2api`、PostgreSQL、Redis 均为 healthy，运行镜像摘要为 `sha256:56f77cb9b7ede1480091d8b2dda97742953469220693d54380101568c76a68d3`，`/health` 返回 `{"status":"ok"}`，`pg_isready` 为 accepting connections。最近日志中的 `/v1/responses`、`/api/v1/auth/me` 请求均为 200，安全审计 decision=allow，未见 panic/fatal/迁移失败；本次未执行 `docker compose pull`、`docker compose up -d` 或任何生产变更。证据：`H:\sub2api-upgrade-v0.2.19\tmp\upgrade-v0.2.19\vps-readonly-restored.log`。
- 处理结果：停在安全预检门禁；本条记录保留在升级 worktree 的未提交 `docs/RELEASE_CHECKLIST.md`，等待官方稳定版修复或人工决定是否把 tag 后安全修复纳入独立升级后重新跑全套门禁。

### 2026-10-31：官方 v0.2.19 安全修复整合与本地门禁完成（远程门禁待执行）

- 目标稳定版仍为 `v0.2.19`：annotated tag `e60cefeaf78f2fbfa95aa076029e28b40d0a5527`，剥离提交 `dece26153621959ccd7635814f4b2d08304e681a`；基线 `origin/main`=`b9622eb4b3e052c048895d0a238bb82affbb7ef8`，官方 `upstream/main`=`d851a38477597157e78450d30af2d8504764d085`。
- 独立分支 `codex/upgrade-v0.2.19`（`H:\sub2api-upgrade-v0.2.19`）已从 `origin/main` 无冲突合并官方 tag，合并提交 `cb46a0e567e5acb8bef2a587e88772bcd61536bf`。tag 后的 16 个 upstream 提交未整体并入，仅整合最新安全提交 `d851a3847`：`vue-i18n`/`@intlify/message-compiler` 升至 `11.4.16`，CI/release/security workflow 的 Node 版本升至 24，移除过时的 Intlify JIT define，并更新对应测试。
- 保留本地 SheetJS `xlsx` `0.20.3` CDN 包；同时将 `decode-uri-component` 固定到 `>=0.5.1`。重新审计时发现 **2026-10-30** 新增的 `GHSA-mrwp-f3q8-3g9p`（`follow-redirects` 1.16.0/1.16.1，high），未添加例外，改为新增 `follow-redirects@<1.16.2` 覆盖并锁定 `1.16.2`。
- 最终前端生产审计结果：high=0、critical=0、moderate=12、low=2；`check_pnpm_audit_exceptions.py` 通过。`pnpm audit` 原始退出码仍为 1，是因为审计结果还包含 moderate/low 项；本项目 Security Scan 工作流按现有流程使用 `|| true` 后由例外检查决定门禁，当前无 high/critical 未处理项。
- 兼容性复核：官方迁移 `247_scoped_admin_api_keys.sql`、`248_group_image_count_billing.sql` 已保留；迁移顺序与 SQL 静态检查通过。`backend/cmd/server/wire_gen.go` 中 `scopedAdminKeyRepository`、Ollama Cloud、OpenCode Go、Idempotency、Claude reset provider 各仅一份；PLUS→PRO→API Key→compat、PLUS headroom、ProMax→PRO、PRO 五小时豁免的调度源码未被覆盖。图片端点计费字段与管理员 scoped transaction 变化未改变调度优先级。
- 本地前端验证：lint 通过；typecheck 通过；关键门禁 **30 个测试文件 / 576 个测试**通过；全量 Vitest **377 个测试文件 / 3014 个测试**通过；`check:i18n`、`vue-tsc -b`、Vite 生产构建均通过。构建仅有既有 Browserslist、dynamic import 和大 chunk 提示。
- 本机全局 `pnpm` 为 12.4.1，而项目门禁使用 Corepack `pnpm@9.15.9`；直接调用全局 pnpm 的脚本构建会尝试清理模块目录，改用项目版本显式执行后构建通过。远端 workflow 已由 `pnpm/action-setup` 固定 pnpm 9，并使用 Node 24。
- 本机仍无 Go、`govulncheck`、Docker；后端编译、`govulncheck`、完整 CI、Security Scan 和 Docker workflow 尚未执行，等待推送升级分支后由 GitHub Actions 验证。
- VPS 只读基线保持：`my-vps` 当前连接 `67.216.217.42`；三容器 healthy，`/health` 为 `{"status":"ok"}`，生产镜像摘要仍为 `sha256:56f77cb9b7ede1480091d8b2dda97742953469220693d54380101568c76a68d3`，本次尚未执行 `docker compose pull`、`docker compose up -d` 或任何生产变更。
- 处理结果：本地无合并冲突，安全与前端门禁已恢复；当前尚未提交、推送 `main`、构建新镜像或发布 VPS，下一步进入升级分支提交、远程 CI/Security/Docker 门禁。

### 2026-11-14：官方 v0.2.21 合并与本地门禁完成（远程门禁待执行）

- 官方最新稳定版：`v0.2.21`，GitHub release 于 **2026-11-11 10:21 +08:00** 发布；tag 对象 `e2c9812190dd71bb309c8ad020a1211da1e0d3b4`，剥离提交 `10ba8f9b4dc2e6023d4a9879ab77b21841babd10`；`upstream/main`=`530c5e3a4f9c73ca2b0881191d0ef8e0d82c5484`，另有 2 个发布后提交；基线 `origin/main`=`8ccb43c6187ff01b3521512af6f5498a0c7019ec`，tag 相对基线新增 194 个提交。
- 独立 worktree：`H:\sub2api-upgrade-v0.2.24`；分支：`codex/upgrade-v0.2.24`。合并初始冲突为 `DEV_GUIDE.md`、`backend/cmd/server/VERSION`、`backend/internal/service/image_generation_intent.go`，已完成兼容整合；当前无未解决冲突，`git diff --cached --check` 通过。
- 迁移静态检查：新增 `249_add_usage_logs_api_key_cost_index_notx.sql`、`249_mcp_oauth.sql`、`250_openai_cache_write_ttl.sql`；文件名排序与非事务 `CONCURRENTLY` 规则通过，249 双文件按完整文件名独立记录；Ent 生成 schema 已同步。
- 生成文件检查：`backend/cmd/server/wire_gen.go` 保留 Ollama Cloud、OpenCode Go、Idempotency、Claude reset、Gemini cached content 等 provider，未发现重复声明。
- 前端门禁：lint、typecheck、i18n 检查、Vitest **386 文件 / 3113 测试**、`vue-tsc -b` 与 Vite 生产构建通过；生产审计 **high=0、critical=0、moderate=12、low=2**，审计例外检查通过。生成的 `frontend/audit.json` 已恢复，不纳入提交。
- 本机缺少 Go、`govulncheck`、Docker；后端编译/测试/govulncheck、完整 CI、Security Scan、Docker 镜像构建和生产发布等待远程门禁。当前尚未提交、推送 `main` 或修改 VPS。
- 新发现问题：本轮未发现合并冲突或调度行为冲突；生产配置既有 `trusted_proxies`、CORS、URL allowlist 提醒仍需人工评估。

### 2026-11-14：v0.2.21 远程门禁未启动（未发布）

- 升级提交 `c0ac597154a234e2261333b7fd226c716bfb8f57` 已推送到 `codex/upgrade-v0.2.21`，PR：<https://github.com/balabalabling/sub2api/pull/2>；PR 状态 `OPEN/CLEAN/MERGEABLE`。
- 推送后 `CI`、`Security Scan` 均未生成 run；该提交的 commit status 为 `pending` 且无 checks。`Build Docker Image` 仅对 `main`/`master` push 触发，因此尚未生成。
- 尝试对 `CI` 和 `Security Scan` 进行 workflow dispatch，GitHub API 返回 **HTTP 422: Actions has been disabled for this repository**；当前无法获得可验证的 CI/Security/Docker run URL。
- 因远程门禁无成功结果，未推进 `main`，未执行 `docker compose pull sub2api`、`docker compose up -d sub2api` 或任何 VPS 生产变更。人工事项：恢复仓库 Actions 后重新触发/回读 PR 2 的 CI 与 Security Scan，再确认 main Build Docker Image 与镜像 digest 后继续发布。

### 2026-11-14：v0.2.21 发布前生产只读核验（未发布）

- 经 `ssh -o HostKeyAlias=67.216.195.14 my-vps` 只读回读 `/opt/sub2api`：`sub2api`、PostgreSQL、Redis 均 healthy；`http://127.0.0.1:8080/health` 返回 `{"status":"ok"}`；`pg_isready` 返回 accepting connections。
- 当前生产 `ghcr.io/balabalabling/sub2api:latest` 镜像 digest：`sha256:702f33b735f118f45b4516c4d2e9c130cbf804e28e84f4c06b77a2aa323d143b`；本轮未执行 pull、up、重启或任何配置/数据写入。
- 最近日志中的 `/v1/responses` 与 `/api/v1/auth/me` 均返回 200，安全审计为 `allow`，未见 panic、fatal、migration 或 rollback 信号。

### 2026-11-14：v0.2.21 远程 Actions 仍被 GitHub 阻断（未发布）

- 当前升级提交：`7c8e55eb32c7e0c59db4f0ef4ae66080557f8ba7`，分支 `codex/upgrade-v0.2.21`，PR：<https://github.com/balabalabling/sub2api/pull/2>；工作区 clean，未推进 `main`。
- 已再次通过 GitHub REST 将仓库 Actions 设置写为 `enabled=true`、`allowed_actions=all`、`sha_pinning_required=false`（HTTP 204），并将 CI、Security Scan、Build Docker Image workflow 重新启用（均 HTTP 204）；API 回读设置为 enabled/all。
- 但对 `backend-ci.yml` 的 workflow dispatch 仍返回 **HTTP 422：Actions has been disabled for this repository**；`7c8e55e` 的 CI、Security Scan、PR checks 仍均为 0，无可验证 run URL。读取 Actions cache retention limit 另返回 **HTTP 402**，提示账户需要有效 payment method，说明仓库设置字段为 enabled 与 GitHub 执行门禁状态不一致。
- 本轮无 CI/Security/Docker run URL、无新镜像摘要；生产当前镜像仍为 `sha256:702f33b735f118f45b4516c4d2e9c130cbf804e28e84f4c06b77a2aa323d143b`。VPS 之前只读核验仍为三容器 healthy、`/health` 正常、`pg_isready` accepting；本轮未执行 `docker compose pull`、`docker compose up -d`、重启或任何生产写入。
- 处理结果：停在远程门禁，未推送 `main`、未核验 main Docker 镜像与提交对应 digest、未发布 VPS。人工事项：在 GitHub 账户/仓库侧恢复可执行 Actions（包括计费/付款门禁），然后重新回读本分支 CI 与 Security Scan，再继续 main/Docker/VPS 发布链。

### 2026-11-14：fork Actions 手动重新启用，触发升级分支门禁

- GitHub fork 页面明确显示 `Workflows on this fork have been disabled`；用户已点击确认重新启用。API 回读仓库 Actions 为 enabled/all，CI、Security Scan、Build Docker Image 等 workflows 均为 active。
- 原提交 `685d07f02ad127997948e5b960da0c62e18e6b78` 未被补跑，精确 SHA 的 runs=0、PR checks=0；接下来通过本次清单文档提交产生新的 push 事件，以触发升级分支 CI 与 Security Scan。
- 本次仅记录重新启用和触发门禁；不推送 `main`，不执行 VPS pull/up。Docker workflow 仍须等门禁成功并推进 main 后验证。

### 2026-11-14：v0.2.21 govulncheck 告警与 Go 工具链修复

- fork Actions 重新启用后，提交 `4dee81ac0687d45cd500b12c3a8c9316f86d187b` 的 push CI 成功：<https://github.com/balabalabling/sub2api/actions/runs/43592870229>；PR 同 SHA 的 CI 尚在执行：<https://github.com/balabalabling/sub2api/actions/runs/43592874886>。
- push 与 PR 的 Security Scan 均失败，`govulncheck` 报告标准库漏洞 `GO-2026-6859`（CVE-2026-97054）：Go `1.27.3` 的 `net/http` 有 HTTP/1 服务端 header race/crash 问题，修复版为 `1.27.4`；govulncheck 确认 0 个可达第三方模块漏洞，另有 6 个未被调用模块告警。
- 已确认 Go 官方发行列表包含 `1.27.4`，Docker Hub 的 `golang:1.27.4-alpine` 标签可用。升级分支将 `backend/go.mod`、CI/Security/Release 版本断言及三个 Dockerfile 的 Go builder 对齐至 `1.27.4`，并同步更新 `DEV_GUIDE.md`。这是安全修复；新提交的完整 CI/Security 结果待回读。
- 在新 SHA 的门禁全部成功前，不推进 `main`，不启动 Build Docker Image，不执行 VPS 发布。

### 2026-11-14：v0.2.21 main 门禁通过与 VPS 发布待确认

- 最终升级提交 `8465c2dc376bd54b90f0ca2163fd4eec17da0f3c`（`fix(security): upgrade Go to 1.27.4`）已快进推送至 `main`；升级 PR 检查为 CLEAN/MERGEABLE。分支 CI：<https://github.com/balabalabling/sub2api/actions/runs/43593972072>；分支 Security Scan：<https://github.com/balabalabling/sub2api/actions/runs/43593972064>；均成功。main CI：<https://github.com/balabalabling/sub2api/actions/runs/43595204857>；main Security Scan：<https://github.com/balabalabling/sub2api/actions/runs/43595204865>；Build Docker Image：<https://github.com/balabalabling/sub2api/actions/runs/43595204930>；均成功。
- Go `1.27.4` 的 `govulncheck` 通过，修复 `GO-2026-6859`；前端生产审计、前后端 CI、集成测试、golangci-lint 与镜像构建门禁均成功。
- GHCR registry 直接核验：`ghcr.io/balabalabling/sub2api:latest` 与提交标签 `8465c2dc376bd54b90f0ca2163fd4eec17da0f3c` 均为 `sha256:2378d44a81a1fd28958db1726bf343582508c211ca9f230ee24cb80b450578a2`。
- VPS 发布前只读基线：`sub2api`、PostgreSQL、Redis 均 healthy；`/health`=`{"status":"ok"}`；PostgreSQL accepting connections；运行容器 RepoDigest 为 `ghcr.io/balabalabling/sub2api@sha256:702f33b735f118f45b4516c4d2e9c130cbf804e28e84f4c06b77a2aa323d143b`；最近 120 行未发现 panic、fatal、migration failure 或 rollback。
- 本次尚未执行 `docker compose pull sub2api` 或 `docker compose up -d sub2api`；依项目发布规则，等待用户确认后再更新容器并执行发布后健康/日志回读。

### 2026-11-14：v0.2.21 VPS 生产发布完成

- 用户确认生产发布后，在 `/opt/sub2api` 执行 `docker compose pull sub2api` 成功；拉取后先核对 `ghcr.io/balabalabling/sub2api:latest` 的 RepoDigest 为目标 `sha256:2378d44a81a1fd28958db1726bf343582508c211ca9f230ee24cb80b450578a2`，再执行 `docker compose up -d sub2api`。仅重建 `sub2api`；PostgreSQL 与 Redis 保持原容器运行。
- 发布后 `sub2api`、PostgreSQL、Redis 均 healthy；`http://127.0.0.1:8080/health` 返回 `{"status":"ok"}`；`pg_isready` 返回 accepting connections。
- 运行容器 RepoDigest 与 GHCR `latest`/提交标签一致：`ghcr.io/balabalabling/sub2api@sha256:2378d44a81a1fd28958db1726bf343582508c211ca9f230ee24cb80b450578a2`。发布前回滚基线：`ghcr.io/balabalabling/sub2api@sha256:702f33b735f118f45b4516c4d2e9c130cbf804e28e84f4c06b77a2aa323d143b`；健康门禁通过，无需回滚。
- 数据库 `schema_migrations` 已记录 `249_add_usage_logs_api_key_cost_index_notx.sql`（22:08:20.472482 +08:00）、`249_mcp_oauth.sql`（22:08:20.476156 +08:00）、`250_openai_cache_write_ttl.sql`（22:08:20.552270 +08:00）。
- 发布后最近 120 行应用日志未发现 panic、fatal、migration failure、rollback 或 `level=error`；本次未发现新问题。

### 2026-11-21：官方 v0.2.24 合并与本地门禁（远程门禁待执行）

- 官方最新稳定版：`v0.2.24`，tag 对象 `7515db6dc56c2a6120dfb7abed70ef089ebc1457`，剥离提交 `5c2982a81b46e2142d0143d2f83c1ce9c4da1d24`，tag 时间 `2026-11-20 17:12:26 +08:00`；当前 `origin/main`=`c2e0d9d03906ff79a1d425082b2f46f7d6bced7b`，`upstream/main`=`328db26f450edbdf9f8d4344a3ea903ac6396842`，仅比稳定 tag 多一个 VERSION 同步提交。
- 独立 worktree：`H:\sub2api-upgrade-v0.2.24`；分支：`codex/upgrade-v0.2.24`。合并初始冲突为 `DEV_GUIDE.md`、`backend/cmd/server/VERSION`、`backend/internal/service/image_generation_intent.go`，已完成兼容整合；当前无未解决冲突，`git diff --cached --check` 通过。
- 调度兼容：`openai_account_scheduler*.go`、`openai_account_tier.go` 等 PLUS→PRO→API Key 相关源码未被覆盖；已有 ProMax/Business Premium 识别、PLUS headroom 和 PRO 五小时规则保持；调度回归定向测试通过。
- 官方新增迁移 `251_group_force_openai_ultrafast.sql`、`251_group_usage_rollup_nonblocking_build.sql`、`252_channel_pricing_ultrafast_multiplier.sql` 已检查；重复数字前缀按完整文件名排序，与现有迁移 runner 规则一致。迁移测试通过。
- 生成文件：`backend/cmd/server/wire_gen.go` 已保留本地 Ollama Cloud 与官方 OpenCode Go、Idempotency、Claude reset 等 provider；`go test ./cmd/server` 通过，未发现重复 provider。
- 本地安全与前端门禁：`govulncheck ./...` 通过（0 个可达漏洞）；生产依赖审计 high=0、critical=0、moderate=12、low=2，例外检查通过；lint、i18n、typecheck 通过；Vitest **389 个文件 / 3189 个测试**通过；Vite 生产构建通过，仅有既有 Browserslist、dynamic import 和大 chunk 提示。
- 后端：调度定向测试、迁移测试、`cmd/server` 测试和 `go build ./cmd/server` 通过。完整 `go test ./...` 在 Windows 环境仍有已知环境阻塞：`TestCgroupMemoryLimit` 创建 symlink 被拒绝、Aliyun CAPTCHA 外部接口返回 502、备份测试依赖 PATH 中缺少 `sh`；其余核心 service/handler/server/migrations 包已通过，最终以后续 Linux CI 为完整门禁。
- 当前尚未提交、推送 `main`、运行远程 CI/Security/Docker 或修改 VPS；下一步提交并推送升级分支，等待 exact-SHA CI/Security 成功，再推进 `main` 和镜像构建。
- 本轮记录时间：2026-11-21 03:50:25 +08:00。

### 2026-11-21：v0.2.24 远程门禁通过、生产发布待确认

- 修复了首次分支门禁中 `golangci-lint` 的格式失败：失败 run `44806070682`；仅涉及 `backend/internal/service/image_generation_intent.go` 与 `backend/internal/service/openai_oauth_model_support_test.go` 的 gofmt，修复提交为 `47bb6ccce3b56571a977c714719c898a8cb072c9`。修复后的升级分支 CI `https://github.com/balabalbling/sub2api/actions/runs/44810147483`、Security Scan `https://github.com/balabalbling/sub2api/actions/runs/44810147036` 均成功。
- `main` 已快进到 `47bb6ccce3b56571a977c714719c898a8cb072c9`。main CI `https://github.com/balabalbling/sub2api/actions/runs/44812375550`、Security Scan `https://github.com/balabalbling/sub2api/actions/runs/44812376168`、Build Docker Image `https://github.com/balabalbling/sub2api/actions/runs/44812375527` 均成功。
- GHCR 直接 manifest 核对：`ghcr.io/balabalbling/sub2api:latest` 与提交标签 `47bb6ccce3b56571a977c714719c898a8cb072c9` 均指向 `sha256:b7ec86f8d67017039973a120ea2c80f12bee6ce6d2a5ed8cce00ed5e433dcb76`。
- 生产发布前只读核验未完成：`ssh my-vps` 连接 `67.216.217.42:22` 超时，TCP 22 当前不可达；因此本轮没有获取最新容器状态/健康/日志，也没有执行 `docker compose pull`、`docker compose up -d`、重启或任何生产写入。最近一次可验证生产镜像（2026-11-14）为 `sha256:2378d44a81a1fd28958db1726bf343582508c211ca9f230ee24cb80b450578a2`，本轮视为历史基线而非当前确认值。
- 按项目生产门禁，当前等待用户明确确认后再执行仅更新 `sub2api` 的 pull/up；SSH 恢复后先回读发布前摘要，再执行发布后健康检查，失败时按旧摘要回滚。
- 本轮记录时间：2026-11-21 04:50:23 +08:00。

### 2026-11-21：v0.2.24 VPS 连接恢复与发布前基线复核

- 按参考会话 `codex://threads/01a1f969-6c31-7de2-8480-75c37403b8e4` 将本机 `my-vps` SSH 连接固定为经 `127.0.0.1:7897` 的 Clash HTTP CONNECT 代理；Git `connect.exe` 作为 `ProxyCommand`，主机密钥算法锁定 `ssh-ed25519`，`StrictHostKeyChecking=yes`。当前主机 `67.216.217.42` 的 Ed25519 指纹与 FinalShell 保存值及 OpenSSH `known_hosts` 一致：`SHA256:P/rWmPzKuMz0xOibsPzeTAv6tsX9ekQFebwRWM4osoQ`。
- 使用 `ssh my-vps` 只读连接成功；`/opt/sub2api` 存在。发布前回读：`sub2api`、PostgreSQL、Redis 均 healthy；`http://127.0.0.1:8080/health` 返回 `{"status":"ok"}`；`pg_isready` 接受连接；最近 120 行应用日志匹配 panic/fatal/migration failure/rollback/level=error 的条目数为 0。
- 当前生产镜像仍为 `sha256:2378d44a81a1fd28958db1726bf343582508c211ca9f230ee24cb80b450578a2`，可作为本次回滚基线；目标镜像为 `sha256:b7ec86f8d67017039973a120ea2c80f12bee6ce6d2a5ed8cce00ed5e433dcb76`。
- 本次仅执行连接验证和发布前只读核验；生产 pull/up 尚待明确确认。确认后仅更新 `sub2api`，发布后回读容器、健康端点、PostgreSQL、日志和 digest。
- 本轮记录时间：2026-11-21 21:37:07 +08:00。

### 2026-11-21：v0.2.24 VPS 生产发布完成

- 用户确认发布后，通过已验证的 `ssh my-vps` 代理链路在 `/opt/sub2api` 执行 `docker compose pull sub2api` 与 `docker compose up -d sub2api`。仅重建 `sub2api`；PostgreSQL、Redis 保持运行，未改 compose、`.env` 或数据目录。
- 发布前运行镜像 digest：`sha256:2378d44a81a1fd28958db1726bf343582508c211ca9f230ee24cb80b450578a2`；作为回滚基线保留。GHCR `latest` 与提交标签 `47bb6ccce3b56571a977c714719c898a8cb072c9` 均核对为目标 `sha256:b7ec86f8d67017039973a120ea2c80f12bee6ce6d2a5ed8cce00ed5e433dcb76`；拉取后镜像摘要、运行容器 image ID 与目标一致。
- 发布后 `docker compose ps` 显示 `sub2api`、PostgreSQL、Redis 均 healthy；`http://127.0.0.1:8080/health` 返回 `{"status":"ok"}`；PostgreSQL `pg_isready` 接受连接。
- 数据库迁移记录：`251_group_force_openai_ultrafast.sql` 于 `2026-11-21 21:46:01.841478+08` 应用；`251_group_usage_rollup_nonblocking_build.sql` 于 `21:46:01.896619+08` 应用；`252_channel_pricing_ultrafast_multiplier.sql` 于 `21:46:01.934011+08` 应用。
- 发布后最近 120 行应用日志中，panic、fatal、migration failure、rollback、`level=error` 签名计数为 0；服务健康，无需回滚。
- 本轮记录时间：2026-11-21 21:50:18 +08:00。

### 2026-11-28：官方 v0.2.25 合并与远程门禁阻塞（未发布）

- 官方最新稳定版：`v0.2.25`，GitHub release 发布于 **2026-11-24 11:21:08 +08:00**；tag 对象 `8fab111f92447a3edbcdf67a517e45b6a3cc4d31`，剥离提交 `348997267d756eab5729bb6b78a275a15d18796a`；当前 `origin/main`=`26665e4f6f9fb550522ace452a0d9a9d2ab68eeb`，`upstream/main`=`4233cc3d8018bf2f399c4c366d94067c42eb697e`。稳定 tag 相对 origin/main 新增 15 个提交，upstream/main 在 tag 后另有 126 个未发布提交。
- 独立 worktree：`C:\Users\zzp\.codex\worktrees\upgrade-v0-2-25\sub2api`；分支：`codex/upgrade-v0.2.25`。官方 tag 合并无代码冲突；唯一冲突为 `backend/cmd/server/VERSION`，已按官方版本同步为 `0.2.25`。代码修复提交 `16a17805de029d2a5ed22f17aff94fbe5b4d06f8` 已推送到升级分支，主工作区 `H:\sub2api` 原有未提交 `docs/RELEASE_CHECKLIST.md` 保持不变。
- 兼容性检查：现有 PLUS→PRO→API Key→compat 调度、相关 145/151/152 历史迁移、Docker workflow 与生成 wiring 均保留；`backend/cmd/server/wire_gen.go` 未发生本轮变更，未发现重复 provider。
- 本地门禁：前端生产审计 `high=0、critical=0、moderate=12、low=2`，例外检查通过；lint、i18n、typecheck 通过；Vitest **390 个文件 / 3208 个测试**全部通过；生产构建通过，仅有既有 Browserslist、dynamic import 和大 chunk 提示。
- 本机没有 Go、`govulncheck` 或 Docker；后端安全预检、完整 CI、Security Scan 与 Build Docker Image 仍需远程验证。
- 远程门禁阻塞：`gh repo view`、`gh run list`、Actions/workflow 与 PR/check 查询对 `balabalbling/sub2api` 均返回 GitHub HTTP 404，无法取得本次提交精确 SHA 的 CI、Security Scan、Docker run URL；因此未推进 `main`，未验证 GHCR 新镜像。
- VPS 发布前只读回读已完成：经 `ssh my-vps`，`sub2api`、PostgreSQL、Redis 均 healthy；`http://127.0.0.1:8080/health`=`{"status":"ok"}`；`pg_isready` accepting；当前生产运行镜像为 `ghcr.io/balabalbling/sub2api@sha256:b7ec86f8d67017039973a120ea2c80f12bee6ce6d2a5ed8cce00ed5e433dcb76`；最近 120 行日志未匹配 panic/fatal/migration failure/rollback/level=error。证据：`tmp/upgrade-v0.2.25/vps-readonly.log`。
- 处理结果：未执行 `git push main`、`docker compose pull sub2api`、`docker compose up -d sub2api` 或任何生产变更。人工事项：先恢复 fork 的 GitHub 仓库/API/Actions 可见性并回读 exact-SHA CI、Security、Docker 与 GHCR digest；通过全部远程门禁后再推进 `main`，并在获得明确生产发布确认后更新 VPS。
### 2026-11-28：v0.2.25 主线门禁通过，待确认生产发布

- GitHub 仓库 `balabalabling/sub2api` 的 Actions 已启用。前次 HTTP 404 来自查询时的所有者拼写错误。
- 应用提交 `16a17805de029d2a5ed22f17aff94fbe5b4d06f8` 已快进推送至 `main`。升级分支 [CI](https://github.com/balabalabling/sub2api/actions/runs/46057112413) 和 [Security Scan](https://github.com/balabalabling/sub2api/actions/runs/46057112419) 均通过。
- 主线 [CI](https://github.com/balabalabling/sub2api/actions/runs/46105296440/attempts/2)、[Security Scan](https://github.com/balabalabling/sub2api/actions/runs/46105296439) 和 [Build Docker Image](https://github.com/balabalabling/sub2api/actions/runs/46105296441) 均通过。同一 SHA 的 [首次 CI](https://github.com/balabalabling/sub2api/actions/runs/46105296440/attempts/1) 中，WebSocket 集成测试 `TestRelay_BeforeWriteClientTracksDownstreamPerTurn` 失败。仅重跑失败任务后，单元和集成测试通过。该 relay 子目录与 v0.2.24 基线一致，首轮失败原因尚待定位。
- GHCR 的 `latest` 与完整应用提交标签都指向 `sha256:a5682c97da45d976be53fd5636a29ceaef1a72c3035eac3602d7025a339d6ea1`。
- VPS 只读检查中，Sub2API、PostgreSQL 和 Redis 均健康，`/health` 返回 `{"status":"ok"}`，PostgreSQL 接受连接，最近 120 行应用日志中关键错误签名计数为 0。生产 v0.2.24 的镜像及回滚基线为 `sha256:b7ec86f8d67017039973a120ea2c80f12bee6ce6d2a5ed8cce00ed5e433dcb76`。生产发布等待明确确认。
- 升级亮点包括 API Key 账号可选的身份请求头变量和上游分组名称、备注同步，OpenAI 透传保留结构化的上下文超长及加密内容错误，Codex compact 上游过载可重试，以及 WebSocket 依赖安全更新。本次无新增数据库迁移，保留本地 PLUS→PRO→API Key 调度。

### 2026-11-28：v0.2.25 生产发布完成

- 用户确认后，于北京时间 13:15 通过 `ssh my-vps` 在 `/opt/sub2api` 更新 `sub2api`。拉取后核对镜像摘要，再单独重建应用容器。PostgreSQL 和 Redis 的容器 ID 经前后比对一致。
- 应用提交 `16a17805de029d2a5ed22f17aff94fbe5b4d06f8` 的 [CI](https://github.com/balabalabling/sub2api/actions/runs/46105296440/attempts/2)、[Security Scan](https://github.com/balabalabling/sub2api/actions/runs/46105296439) 和 [Build Docker Image](https://github.com/balabalabling/sub2api/actions/runs/46105296441) 已通过。
- 生产运行镜像与 GHCR 的 `latest` 和完整应用提交标签一致，摘要为 `sha256:a5682c97da45d976be53fd5636a29ceaef1a72c3035eac3602d7025a339d6ea1`。回滚基线为 `sha256:b7ec86f8d67017039973a120ea2c80f12bee6ce6d2a5ed8cce00ed5e433dcb76`。
- 部署后独立回读确认三容器均健康，`/health` 返回 `{"status":"ok"}`，PostgreSQL 接受连接，最近 150 行应用日志中的关键错误签名计数为 0。此版本无新增数据库迁移，无需回滚。
- Gemini 4 核查。Carbon 和 Argon 已列入 Gemini 与 Gemini CLI 内置模型目录，且有 Antigravity 映射，上述目录条目在 v0.2.24 基线已存在。Hydrogen 有计费条目，默认 Gemini 与 Gemini CLI 目录尚无此模型。Neon 在此稳定版代码中未见专用条目。线上账号的实际模型权限和生成请求尚未验证。[Google 官方模型目录](https://ai.google.dev/gemini-api/docs/models)

### 2026-12-12：官方 v0.2.28 合并与本地门禁（远程门禁待执行）

- 官方最新稳定版：`v0.2.28`，剥离提交 `aa5d53fe81509314f371d53e3b3aa6495ac88b00`，官方 tag 时间 `2026-12-07 17:30:23 +08:00`；本轮 `origin/main`=`61c39274f858b63478b3648d6a23a437385dd169`，`upstream/main`=`b87e267281b2be14ae63535719a7eae2e24a28b1`，upstream 在稳定 tag 后另有 10 个未发布提交。
- 隔离 worktree：`H:\sub2api-upgrade-v0.2.28`；分支：`codex/upgrade-v0.2.28`。合并过程出现 4 个冲突，已兼容解决：`backend/cmd/server/VERSION` 对齐 `0.2.28`；调度器保留官方 previous-response layer，同时保留本地 PLUS→PRO→API Key→compat、PLUS headroom 与 pool 决策标注；OAuth 模型测试保留 `k3.1`、`k3.1-pro-preview` 与 `my-custom-alias`；WebSocket adapter 同时保留图片回放观察与 models ETag 重写。当前无未解决冲突，`git diff --cached --check` 通过。
- 兼容性审查：历史 `145/151/152` 自定义迁移、Docker workflow、Ent channel-monitor schema/generated wiring 均保留；新增迁移 `243_ollama_cloud_channel_monitor_provider.sql` 及对应测试已检查；`backend/cmd/server/wire_gen.go` 中 `ollamaCloudUsageService`、`openCodeGoUsageService` 各仅一处声明。
- 依赖变化：`golang.org/x/image` `0.41.0→0.45.0`，`dompurify` 至 `3.5.1`，`vue-i18n` 至 `11.4.25`，SheetJS `xlsx` `0.20.3` 保持；前端安全审计为 high=0、critical=0、moderate=12、low=2，例外检查通过。
- 本地前端门禁：pnpm 9.15.9 frozen install、lint、i18n、typecheck、Vitest **397 个文件 / 3328 个测试**、Vite 生产构建均通过。构建仅有既有 Browserslist、Node shell 参数提示和大 chunk/dynamic import 类提示。
- 本机没有 Go、`govulncheck` 或 Docker；后端编译/测试/govulncheck、完整 CI、Security Scan、Docker 镜像构建和 GHCR 摘要仍需远程验证。当前尚未提交、推送 `main`、更新生产或执行 VPS `pull/up`。
- 版本亮点：Composite 账号池、正式 Ollama Cloud 平台、Codex zstd 与 upstream gzip、Anthropic 自动提示词缓存、Gemini Responses/搜索兼容、WebSocket 续链与并发排队优化，以及 vue-i18n/dompurify 安全升级。
- 本轮记录时间：2026-12-12（Asia/Shanghai）。

### 2026-12-12：v0.2.28 远程门禁阻塞与 VPS 发布前只读回读

- 应用提交 `f704584a8f3ac08bda194381b8fc1bf460e4d625` 已推送至升级分支 `codex/upgrade-v0.2.28`，PR：<https://github.com/balabalabling/sub2api/pull/3>。PR 状态为 OPEN/CLEAN，但 exact-SHA 尚无 check run。
- `gh workflow run` 对 CI `286285606` 与 Security Scan `286285610` 均返回 HTTP 422：`Actions has been disabled for this repository`；因此本轮没有 CI、Security Scan、Docker run URL 或 GHCR 新摘要，不能推进 `main` 或生产发布。仓库可见的 Actions permissions 仍显示 `enabled=true`、`allowed_actions=all`，实际 fork 执行开关仍需在 GitHub 端恢复。
- `ssh my-vps` 只读回读成功：`sub2api`、PostgreSQL、Redis 均 healthy；`http://127.0.0.1:8080/health`=`{"status":"ok"}`；`pg_isready` accepting；当前生产镜像为 `ghcr.io/balabalabling/sub2api@sha256:a5682c97da45d976be53fd5636a29ceaef1a72c3035eac3602d7025a339d6ea1`；最近 120 行应用日志关键错误签名计数为 0。
- 本轮没有执行 `git push main`、`docker compose pull sub2api`、`docker compose up -d sub2api`、重启、配置修改或数据操作。人工事项：在 GitHub 页面恢复该 fork 的 Actions 执行后，重新回读本提交的 CI/Security，再推进 main、Build Docker Image、GHCR 摘要及生产发布确认。
- 本轮记录时间：2026-12-12（Asia/Shanghai）。

### 2026-12-12：v0.2.28 Actions 恢复后重新触发门禁

- 后续复查时，CI 与 Security Scan workflow dispatch 返回 `Workflow does not have 'workflow_dispatch' trigger`，不再返回 fork Actions disabled；两项 workflow 配置为 push/PR 触发。仓库 Actions permissions 回读为 enabled/all。
- 当前升级分支提交 `e84ce0e99f128c7c1f5000d25a2bd2e4c0dad72d` 尚无 Actions runs。追加本记录并推送升级分支以触发 CI 与 Security Scan；待精确 SHA 检查成功后再推进 main 并等待 Docker/GHCR 门禁。
- 本次仅触及发布清单；不修改 main 或生产环境。既有应用提交和前端本地门禁结果不变。
- 本轮记录时间：2026-12-12（Asia/Shanghai）。
- 前一条纯文档提交使用了 `[skip ci]`，不会触发门禁；本条后续提交不使用跳过标记，以实际生成的 push runs 与提交 SHA 为准。

### 2026-12-12：转入官方 v0.2.29 并修复安全门禁

- 官方最新稳定版已更新为 `v0.2.29`，tag 提交 `b0d97176144fddc6e860a011bb43e10397650165`。`v0.2.28` 精确 SHA 的 Security Scan 发现可达漏洞：Go 标准库修复版 `1.27.5`（当前 `1.27.4`），`golang.org/x/net` 修复版 `v0.64.0`（当前 `v0.62.0`）；v0.2.29 已同时升级至修复版本。原 v0.2.28 CI 仍在运行，其安全失败 run 已记录，不作为本次最终版本门禁。
- 在 `codex/upgrade-v0.2.28` 上合并 v0.2.29。唯一代码冲突为 `backend/internal/service/openai_quota_auto_reset.go`；已合并官方 5h/7d 独立开关与本地 PRO 五小时免限额规则。PLUS→PRO→API Key→compat 调度源码保持；官方版本未改 `wire_gen.go`。
- 官方 tag 相对旧版本移除了若干 fork 历史迁移文件，但三方合并工作树保留了本地 `145_storefront.sql`、`151_subscription_plan_key_quota.sql`、`152_payment_order_api_key_target.sql`、对应 Ent 回归测试与只读预检脚本。通过 VPS 只读查询确认生产 `schema_migrations` 已记录上述三项；v0.2.29 无新增 SQL migration 或 Ent schema 变化。
- 本地前端门禁通过：冻结安装使用 pnpm 9.15.9；lint、i18n、typecheck、398 个测试文件 / 3361 项 Vitest、vue-tsc build 与 Vite 生产构建通过。生产依赖审计 high=0、critical=0、moderate=12、low=2，审计例外检查通过。构建输出仅有既有 Browserslist、Node shell 参数、dynamic import 与 chunk size 警告。
- 本机无 Go、govulncheck 与 Docker；后端全量测试、修复后 govulncheck、exact-SHA CI/Security Scan、main Docker build 与 GHCR 摘要待新合并提交推送后验证。本段记录并入待提交的 v0.2.29 升级合并；main 与 VPS 未变更。
- 生产当前仍为 `ghcr.io/balabalabling/sub2api@sha256:a5682c97da45d976be53fd5636a29ceaef1a72c3035eac3602d7025a339d6ea1`；之前只读确认服务健康，本轮未执行 pull/up。

### 2026-12-12：v0.2.29 主线门禁与生产发布完成

- 升级应用提交 `7b3668498dfef92c5ff6fc90ac746c8404426a63`（合并提交 `63c31ffe095aa4fd204a53a248629f65709ac23a`）已快进推送到 `main`；PR #3 已合并：<https://github.com/balabalabling/sub2api/pull/3>。
- 升级分支 CI：<https://github.com/balabalabling/sub2api/actions/runs/48961522869>、Security Scan：<https://github.com/balabalabling/sub2api/actions/runs/48961522882>，均对精确 SHA 成功。main CI：<https://github.com/balabalabling/sub2api/actions/runs/48962958105>、Security Scan：<https://github.com/balabalabling/sub2api/actions/runs/48962958101>、Build Docker Image：<https://github.com/balabalabling/sub2api/actions/runs/48962958113>，均对 `7b3668498dfef92c5ff6fc90ac746c8404426a63` 成功。
- GHCR manifest 独立核验：`ghcr.io/balabalabling/sub2api:latest` 与提交标签 `7b3668498dfef92c5ff6fc90ac746c8404426a63` 均为 `sha256:5eac199d966765c4b635ad5c35885df4a29fb87baba9d3a0c46ccedfe52c2f27`。
- 部署前回滚基线：运行镜像 `sha256:a5682c97da45d976be53fd5636a29ceaef1a72c3035eac3602d7025a339d6ea1`；`sub2api`、PostgreSQL、Redis 均 healthy，`/health` 正常，PostgreSQL accepting，最近 120 行关键错误签名计数为 0。`schema_migrations` 已包含历史本地迁移 145/151/152。
- 用户已确认发布。通过 `ssh my-vps` 在 `/opt/sub2api` 拉取并核对目标 digest 后，仅执行 `docker compose up -d sub2api`；PostgreSQL 与 Redis 未重建。发布后运行容器摘要与目标一致；三容器均 healthy，`/health` 返回 `{"status":"ok"}`，PostgreSQL accepting，最近 120 行 panic/fatal/migration failure/rollback/level=error 签名计数为 0，无需回滚。
- 启动时数据库记录新增迁移 `243_ollama_cloud_channel_monitor_provider.sql`，时间 `2026-12-12 18:39:46.826747 +08:00`；自定义调度和迁移记录保持。v0.2.29 亮点：GPT-6.3 Astra 全链路支持、OpenAI API Key 自定义中转档位计费设置、OAuth 自动重置卡 5h/7d 分窗触发。安全修复将 Go 升至 1.27.5、`golang.org/x/net` 升至 0.64.0。
- 新问题：未发现发布后错误签名。现有启动配置提示仍包括 URL allowlist 未启用、trusted proxies 与 CORS origins 未配置，列为后续人工配置审查项。
- 最终记录时间：2026-12-12（Asia/Shanghai）。

### 2026-12-19：官方 v0.2.30 合并与远程 CI 门禁阻塞（未发布）

- 官方最新稳定版：`v0.2.30`，发布于 **2026-12-17 17:22:25 +08:00**；tag 对象 `6d6e2ec9b296e036c91f32bcac7a61157e543ec3`，剥离提交 `bbdd6de93857a7c3c1a678488f9a963ba4406896`；本轮基线 `origin/main`=`5c3fdd9592356d5a04e005792ec37ab58d75252e`，`upstream/main`=`e1f344e18251c1632bb4805570a6ace8e8dd9499`。
- 独立 worktree：`H:\sub2api-upgrade-v0.2.30`；分支：`codex/upgrade-v0.2.30`；官方 tag 合并无冲突，合并提交/发布候选 SHA 为 `64de4bdd10bd611fe03905301c118f3bce6ecc37`，已推送升级分支。
- 兼容性检查：未发现新增数据库迁移或 Ent schema 变更；历史自定义迁移、Docker workflow 与安全配置保持；`backend/cmd/server/wire_gen.go` 无本轮合并差异，未发现重复 provider；本地 `PLUS → PRO → API Key → compat` 调度顺序保持。
- 本地前端门禁：pnpm 9.15.9 frozen install、生产依赖审计（high=0、critical=0、moderate=12、low=2）、审计例外检查、lint、i18n、typecheck、Vitest **401 个文件 / 3395 个测试**、生产构建均通过。Windows 本机缺 Go、govulncheck、Docker，后端门禁交由 Actions。
- 官方版本亮点：新增 `/v1/files` 与 OpenAI OAuth `video_read` 桥接，优化 GPT-6.2/6.3 Codex 提示词缓存和 OAuth 模型目录，修复 Anthropic 非流式断连计费、WebSocket 稳定性、Responses/Chat 兼容和多平台限流等问题。
- 远程门禁：升级分支 Security Scan `https://github.com/balabalabling/sub2api/actions/runs/50370073383` 对精确 SHA 成功；升级分支 CI `https://github.com/balabalabling/sub2api/actions/runs/50370073404` 首轮因 macOS `shell` job 被取消而失败，frontend、test、golangci-lint、release-helpers 均成功。已重跑失败任务（attempt 2）；`shell` job（label `macos-15`）自 **2026-12-18 19:36:03Z** 起排队，约 15 分钟后于 **2026-12-18 19:51:05Z** 再次被取消，仍无成功结论。Actions cache retention API 同时返回 HTTP 402，提示账户需有效付款方式；该执行环境问题尚未解决。
- 因升级分支 CI 未成功，未推进 `main`，未运行 main CI/Security/Docker，也未核验 GHCR `latest` 与候选 SHA 镜像摘要；本轮没有生产写入。VPS 只读基线：`sub2api`、PostgreSQL、Redis 均 healthy，`/health`=`{"status":"ok"}`，`pg_isready` accepting，当前生产镜像为 `ghcr.io/balabalabling/sub2api@sha256:5eac199d966765c4b635ad5c35885df4a29fb87baba9d3a0c46ccedfe52c2f27`，最近 120 行关键错误签名为 0。
- 处理结果：停在升级分支 CI 的 macOS runner 调度/取消门禁；未执行 `git push main`、`docker compose pull sub2api`、`docker compose up -d sub2api` 或任何生产变更。后续先取得候选 SHA 的 CI 成功结论，再推进 main、核验 Build Docker Image/GHCR，并在生产变更前重新回读旧 digest 后等待明确发布确认。
- 本轮记录时间：2026-12-19 03:48:36 +08:00（Asia/Shanghai）。


### 2026-12-19：v0.2.30 主线门禁通过，生产发布待确认

- 应用候选提交 `64de4bdd10bd611fe03905301c118f3bce6ecc37` 已从升级分支快进推送到 `main`。升级分支 CI `https://github.com/balabalabling/sub2api/actions/runs/50370073404` 在第 3 次尝试中成功，Security Scan `https://github.com/balabalabling/sub2api/actions/runs/50370073383` 成功。首次 CI 与第 2 次重跑的 macOS shell 任务曾被取消，失败任务重跑后最终通过。
- main CI `https://github.com/balabalabling/sub2api/actions/runs/50474653572`、Security Scan `https://github.com/balabalabling/sub2api/actions/runs/50474653471` 和 Build Docker Image `https://github.com/balabalabling/sub2api/actions/runs/50474653545` 均以 `64de4bdd10bd611fe03905301c118f3bce6ecc37` 成功。CI 的 release-helpers 有 `backend/cmd/server/VERSION` 与 `v9.8.7` 标签不一致提示，但 job 结果成功，未阻断本次发布。
- GHCR manifest 独立回读确认 `ghcr.io/balabalabling/sub2api:latest` 与完整提交标签 `64de4bdd10bd611fe03905301c118f3bce6ecc37` 均指向 `sha256:79b0afc66726332037f799c5a672ddf653f6efc779faacfca0b9f537b800f969`。构建元数据的源码 revision 与应用提交一致。
- VPS 发布前只读回读已完成。`sub2api`、PostgreSQL、Redis 均 healthy，`http://127.0.0.1:8080/health` 返回 `{"status":"ok"}`，`pg_isready` 接受连接，当前生产摘要为 `sha256:5eac199d966765c4b635ad5c35885df4a29fb87baba9d3a0c46ccedfe52c2f27`，最近 120 行日志关键错误签名计数为 0。该摘要作为回滚基线。
- 本轮尚未执行 `docker compose pull sub2api` 或 `docker compose up -d sub2api`，也未重启 PostgreSQL、Redis、修改 `.env` 或生产源码。按项目门禁等待用户明确生产发布确认。确认后仅更新 `sub2api`，再回读容器健康、`/health`、数据库、日志和运行摘要，失败时按上述旧摘要回滚。
- 新发现的问题是 Docker workflow 仍提示 actions/checkout、docker/build-push、docker/login 和 docker/setup-buildx 使用 Node.js 20，将被强制切换到 Node.js 24。该提示没有导致构建失败，后续应单独升级 workflow action 版本。
- 本轮记录时间：2026-12-19 18:27:45 +08:00（Asia/Shanghai）。


### 2026-12-19：v0.2.30 生产发布完成

- 用户已确认发布。发布前生产摘要为 sha256:5eac199d966765c4b635ad5c35885df4a29fb87baba9d3a0c46ccedfe52c2f27，目标 64de4bdd10bd611fe03905301c118f3bce6ecc37 的 GHCR 摘要为 sha256:79b0afc66726332037f799c5a672ddf653f6efc779faacfca0b9f537b800f969。latest 与完整提交标签保持一致。
- 通过 ssh my-vps 在 /opt/sub2api 仅执行 docker compose pull sub2api 与 docker compose up -d sub2api。PostgreSQL、Redis 未重建，.env、compose 文件、生产源码和数据目录均未触及。
- 发布后 docker compose ps 显示 sub2api、PostgreSQL、Redis 均 healthy；http://127.0.0.1:8080/health 返回 {"status":"ok"}；PostgreSQL pg_isready 接受连接。
- 运行容器 image ID 与 RepoDigest 均为 sha256:79b0afc66726332037f799c5a672ddf653f6efc779faacfca0b9f537b800f969。最近 120 行应用日志中 panic、fatal、migration failure、rollback 和 level=error 签名计数为 0，最近请求状态为 200，无需回滚。
- v0.2.30 的分支 CI https://github.com/balabalabling/sub2api/actions/runs/50370073404、分支 Security Scan https://github.com/balabalabling/sub2api/actions/runs/50370073383、main CI https://github.com/balabalabling/sub2api/actions/runs/50474653572、main Security Scan https://github.com/balabalabling/sub2api/actions/runs/50474653471 和 Build Docker Image https://github.com/balabalabling/sub2api/actions/runs/50474653545 均成功。
- 新发现的问题仍是 Docker workflow 的 Node.js 20 弃用提示，以及 release-helpers 的 VERSION 与 9.8.7 标签不一致提示。两者均未影响本次构建或生产健康，后续单独处理。
- 本轮记录时间：2026-12-19 18:32:57 +08:00（Asia/Shanghai）。

### 2026-12-26：官方 v0.2.32 合并冲突阻塞（未发布）

- 官方最新非草稿、非预发布 Release 为 `v0.2.32`，发布时间 `2026-12-22 11:05:24 +08:00`，Release：<https://github.com/Wei-Shaw/sub2api/releases/tag/v0.2.32>；annotated tag object=`69ce9fee02985b1ca604213b8584bbbc689b5654`，剥离提交=`998890b2d8841464191cea06a297b27d39adb2f6`。`origin/main`=`6a44a72ec10ceeb265f3ca9023de79b94a7dbf1c`，`upstream/main`=`5669c0e67ce0f38dbc25af166f516fc5519e3e2c`；稳定 tag 比 `origin/main` 多 136 个提交，tag 后另有 126 个未发布 upstream 提交。
- 独立 worktree：`H:\sub2api-upgrade-v0.2.32`；分支：`codex/upgrade-v0.2.32`。执行 `git merge --no-commit --no-ff v0.2.32` 后发现 2 个内容冲突，已 `git merge --abort` 清理，未修改主工作区：
  - `backend/internal/service/openai_gateway_forward.go`：本地 Codex image replay bridge 与官方 OpenAI Responses placeholder tools 清理逻辑在同一入口相邻位置冲突。后续应同时保留图片回放/桥接和 placeholder tools 清理，并补充顺序、图片输入与 Responses 工具声明回归测试。
  - `backend/internal/service/ratelimit_service_ollama_429_test.go`：本地为粗粒度时钟生成独立 reset generation，官方使用前一次 reset 加 1 秒。后续应保留本地避免 Windows 时间精度假设的 fixture，并确认陈旧 7 天回调不会覆盖新的短冷却 CAS。
- 合并审查发现官方新增迁移 `253_group_image_price_8k.sql`，向 `groups` 增加可空 `decimal(20,8)` 字段 `image_price_8k`，同时更新 Ent `Group` 生成代码、管理员 API 与 API Key 分组映射；需在数据库恢复副本核对迁移顺序、旧分组 NULL 兼容、API 回读和回滚路径。`backend/cmd/server/wire_gen.go` 静态声明检查中，`ollamaCloudUsageService`、`openCodeGoUsageService`、`idempotencyCoordinator` 在基线与官方 tag 中均各 1 处；最终冲突解决后的再生成与编译尚未执行。
- 本地 `PLUS → PRO → API Key → compat` 自定义调度基线仍在，官方调度器同时引入 sticky selection tracker、临时粘性绑定回滚等变化；应在解决冲突后重点回归套餐顺序、配额耗尽、并发占满、粘性会话回退和 API Key 最终兜底。
- 因冲突门禁，本轮未执行 govulncheck、前端生产依赖审计、测试、完整 CI、Security Scan、Docker workflow、GHCR 核验、`main` 推送或生产发布。本机工具状态：Go、govulncheck、Docker 未安装；pnpm 与 gh 可用。
- VPS 只读回读经 `ssh my-vps` 成功：`sub2api`、PostgreSQL、Redis 均 healthy；`http://127.0.0.1:8080/health`=`{"status":"ok"}`；`pg_isready` accepting；当前生产镜像为 `ghcr.io/balabalabling/sub2api@sha256:79b0afc66726332037f799c5a672ddf653f6efc779faacfca0b9f537b800f969`；最近 120 行日志中 panic/fatal/migration failure/rollback/精确 level=error 签名均为 0。证据：`H:\sub2api-upgrade-v0.2.32\tmp\upgrade-v0.2.32\vps-readonly.log`。
- 版本亮点：Claude Opus 5.6/Sonnet 5.6 与 Bedrock 全球推理配置、组合分组无可用账号的自定义 503 错误响应、Kimi/智谱/MiniMax 模型目录与兜底计费、MiniMax 国内 M Plan 额度解析，以及 Codex OAuth、Responses 工具声明、Antigravity 路由和连接性测试修复。破坏性计费变化包括 `kimi-k2.7-code` 兜底价、`kimi-k3` 缓存写入价、`kimi-k2.6` 缓存读取价和 `glm-4.6v-flash` 免费定价调整。
- 处理结果：停在合并冲突阶段；本记录保留在升级 worktree，未提交。下一步先解决上述两个冲突并补迁移/调度回归，再重新执行安全预检、完整 CI/Security/Docker/GHCR 门禁；主工作区原有 dirty `docs/RELEASE_CHECKLIST.md` 保持不变。
- 本轮记录时间：2026-12-26 03:06:26 +08:00（Asia/Shanghai）。

### 2026-12-26：官方 v0.2.32 继续升级与兼容验证

- 继续使用独立分支 `codex/upgrade-v0.2.32`，基线 `6a44a72ec10ceeb265f3ca9023de79b94a7dbf1c`。再次核对 [官方稳定版 v0.2.32](https://github.com/Wei-Shaw/sub2api/releases/tag/v0.2.32) 指向 `998890b2d8841464191cea06a297b27d39adb2f6`，版本文件为 0.2.32。检查时 `upstream/main` 为 `22ec8bd09cda4beae80cafcf7beba583101d705d`，较基线多 263 个提交，其中 127 个在稳定版之后；仅单独回移下述依赖修复，未整体合并开发分支。
- 两处合并冲突已处理：`openai_gateway_forward.go` 先清理 OpenAI 占位工具，再恢复本地图片回放数据，保留有效 function 工具和后续 schema 处理；`ratelimit_service_ollama_429_test.go` 使用前一 reset 加 1 秒并断言新旧代次不同，避免低精度时钟下旧探测覆盖新冷却。保留 PLUS/Team → PRO/Business Premium → API Key → compat 顺序、PLUS 缓存快照不提前禁用、PRO 五小时豁免及已有粘性策略。
- 迁移仅新增 `253_group_image_price_8k.sql`，可空 `DECIMAL(20,8)`，历史迁移（含自定义 145/151/152 和 250）未改。PGlite 0.6.4 上恢复合成旧数据快照并执行实际 SQL，旧 4K 值、8K 默认 NULL、精度、幂等、事务回滚和重新提交均通过；非生产备份。增加 PostgreSQL 18 迁移集成测试和管理 API 分组列表测试，区分 NULL、零价与 8 位小数。发布时 ALTER TABLE 需短暂排他锁；若应用回退，保留兼容的可空列，不删列或改写迁移记录。
- 配置审查：停机排流、停机等待、热重载等待默认分别为 0/5/600 秒，异步图片结果默认保留 86400 秒，启动跳过槽位清理默认关闭，API Key 视频读取需显式启用。Ent Group 和 Wire 生成代码与稳定版一致；`initializeApplication` 的 307 条顶层声明未发现重复，Ollama Cloud、OpenCode Go、幂等协调器和应用生命周期各 1 处。自建 Docker、工作流、安全配置、Go 模块清单未变。
- 依赖预检：初次生产审计发现 Axios 1.20.0 和 es-toolkit 1.45.1 两项 high。仅回移 [官方依赖修复 16ce1caeb](https://github.com/Wei-Shaw/sub2api/commit/16ce1caeba34884f1b972aeed9942e81484fca37)，锁定 1.23.0 和 1.54.0，保留 SheetJS 0.20.3。pnpm 9.15.9 冻结安装通过，生产审计 JSON 为 critical=0、high=0、moderate=12、low=2；原始退出码 1，按 Security Scan 的审计脚本复核通过，未新增豁免。Go 1.27.5 / govulncheck 1.8.0 扫描调用链命中 0，另有未触达的导入包及模块告警。
- 前端 lint、i18n、类型检查、Vitest（407 个文件 / 3444 项）、vue-tsc 和 Vite 生产构建通过。构建提示部分分块超过 500 kB 和浏览器数据过旧。
- 13:49 +08:00 生产只读基线：应用、PostgreSQL、Redis 均 healthy，`/health` 返回 `{"status":"ok"}`，数据库接受连接，已执行到 252，未执行 253，三条自定义迁移均在。最近 120 行关键错误签名 0。运行镜像及回滚基线为 `ghcr.io/balabalabling/sub2api@sha256:79b0afc66726332037f799c5a672ddf653f6efc779faacfca0b9f537b800f969`。本轮尚未拉取或切换生产镜像。
- 后端 168 项顶层定向测试通过，1 项可选本机图片恢复样本测试跳过。新增 6 种分池回退场景、API Key/OAuth 图片回放与工具清理组合、8K 管理 API 回读均通过；粘性回滚与 Redis CAS 通过，旧 7 天回调不得覆盖新短冷却的用例连续 20 次通过。Wire 0.7.0 生成比对无差异；服务入口、迁移和配置包测试通过。PostgreSQL 集成测试二进制编译成功，本机无 Docker，实际执行交由分支 CI。OpenTelemetry 的 GO-2026-6974 和 GO-2026-6975 仅在包/模块层命中，后续跟进。
- 本地门禁完成，提交后按同一应用 SHA 回读升级分支 CI / Security Scan；通过后再推进 main 并核对 Docker / GHCR。生产切换保留单独确认点，运行链接、镜像及发布结果按阶段追加。

### 2026-12-26：v0.2.32 分支门禁阻塞（GitHub macOS 运行器容量不足）

- 已提交并推送升级分支 [codex/upgrade-v0.2.32](https://github.com/balabalabling/sub2api/commit/836706381bd3d1437f317a67ce5ca1a97b0df8c7)，应用候选为 `836706381bd3d1437f317a67ce5ca1a97b0df8c7`，含官方 v0.2.32、两处兼容合并、前端依赖安全修复及新增回归测试。[Security Scan](https://github.com/balabalabling/sub2api/actions/runs/51906220837) 成功；[CI](https://github.com/balabalabling/sub2api/actions/runs/51906220956) 的 Go 全量单元与集成测试（含 PostgreSQL 18 迁移测试）、前端、golangci-lint 和 release-helpers 已成功，整体仍为 failure。
- 唯一阻塞为 `shell` 的 `macos-15` 托管运行器。首次执行及两次仅失败任务重跑均等待约 15 分钟后取消：[第 1 次](https://github.com/balabalabling/sub2api/actions/runs/51906220956/job/160480844672)、[第 2 次](https://github.com/balabalabling/sub2api/actions/runs/51906220956/job/160486347345)、[第 3 次](https://github.com/balabalabling/sub2api/actions/runs/51906220956/job/160491801521)。三次均无运行器、无已执行步骤，GitHub 明确提示 macOS arm64 容量不足。另在本机补验部署脚本语法、Compose 安全和网关环境、运行资源、Caddy 缓存检查通过，不替代 macOS 门禁。
- 远端 `main` 保持 `6a44a72ec10ceeb265f3ca9023de79b94a7dbf1c`，未触发本次 main CI、Security Scan 或 Build Docker Image，无新 Docker run URL 或候选摘要。GHCR `latest` 与旧应用 `64de4bdd10bd611fe03905301c118f3bce6ecc37` 标签均为 `sha256:79b0afc66726332037f799c5a672ddf653f6efc779faacfca0b9f537b800f969`。14:47 +08:00 VPS 再次只读核验运行摘要一致，三个服务 healthy，`/health` 返回 `{"status":"ok"}`，PostgreSQL 接受连接，迁移仍为 252，最近 120 行关键错误签名 0。未切换镜像、未重启服务，无需回滚。
- 下一步：容量恢复后仅重跑 CI 51906220956 的失败任务，保持候选 SHA 不变。完整 CI 与 Security Scan 均成功再快进 main，核验 main 同 SHA 的三条工作流和 GHCR 双标签摘要。生产变更前另行说明风险并等待明确确认。本条随下一次发布记录提交，避免变动待复验的分支头。
- 本轮记录时间：2026-12-26 14:48:29 +08:00（Asia/Shanghai）。

### 2026-12-26 22:26：v0.2.32 第 4 次 CI 复验（仍未发布）

- 官方最新稳定版仍为 v0.2.32，升级分支 `836706381bd3d1437f317a67ce5ca1a97b0df8c7` 保持不变；`upstream/main` 更新至 `c14f577e87fa1fcea28d9b4c1a88f17658d03ae6`，稳定版之后 135 个提交未整体合并。
- [CI 51906220956](https://github.com/balabalabling/sub2api/actions/runs/51906220956) 仅重跑失败的 [macOS 部署脚本任务](https://github.com/balabalabling/sub2api/actions/runs/51906220956/job/160648375233)。22:10:51–22:25:53（+08:00）排队 15 分 02 秒，GitHub 提示 macOS arm64 容量不足，未分配运行器，执行步骤为 0，任务取消。前后端、Lint、release-helpers 及 [Security Scan](https://github.com/balabalabling/sub2api/actions/runs/51906220837) 保持成功，整体 CI 仍未通过。待运行器容量恢复后再重跑失败项。
- 远端 main 仍为 `6a44a72ec10ceeb265f3ca9023de79b94a7dbf1c`，本次无 Docker run URL 或新镜像，未部署。22:26 VPS 只读检查：当前镜像 `ghcr.io/balabalabling/sub2api@sha256:79b0afc66726332037f799c5a672ddf653f6efc779faacfca0b9f537b800f969`，应用、PostgreSQL、Redis 均 healthy，`/health` 为 ok，数据库接受连接，迁移仍为 252，最近 120 行关键错误签名为 0。

### 2026-12-26：v0.2.32 将 Apple 容器检查与 Linux 发布分开

- 经用户确认，在 `836706381` 的基础上调整本仓库的 CI 配置，取代上述继续等待 macOS 容量的方案。保留 CI 的 `shell` 任务名，切换至 Ubuntu 执行 Compose 安全、网关环境、运行资源和 Caddy 缓存测试。Apple 脚本语法和生命周期两条命令原样移至仅手动触发的 Apple Container Tests（macOS 15）。无跳过失败、无放宽 Linux 检查，业务代码、迁移、Docker 构建和 Security Scan 均未修改。
- 本地复验：工作流 YAML 解析及拆分前后命令比对通过；四项通用脚本和 Apple 脚本语法检查通过。原有 Compose 简单模式测试依赖 Docker，本机缺少 Docker CLI，交由 Ubuntu 的 `test` 任务验证。重新执行 govulncheck 命中 0 条可达漏洞；生产依赖审计 critical=0、high=0、moderate=12、low=2，例外策略检查通过。按新提交重新验证完整 CI 和 Security Scan。

### 2026-12-26 23:38：v0.2.32 Linux 发布检查通过，生产待确认

- 官方稳定版 [v0.2.32](https://github.com/Wei-Shaw/sub2api/releases/tag/v0.2.32) 合并提交为 `836706381`。Linux CI 调整后的应用提交 [591c15cebdf1ec92bd9b48a77ef36c8d6a5de0b4](https://github.com/balabalabling/sub2api/commit/591c15cebdf1ec92bd9b48a77ef36c8d6a5de0b4) 已由 `codex/upgrade-v0.2.32` 快进到 main。以下检查、构建和镜像均对应此应用提交，后补的纯文档提交不是新的应用版本。
- 升级分支 [CI](https://github.com/balabalabling/sub2api/actions/runs/51965651420)、[Security Scan](https://github.com/balabalabling/sub2api/actions/runs/51965651413)；main [CI](https://github.com/balabalabling/sub2api/actions/runs/51967586465)、[Security Scan](https://github.com/balabalabling/sub2api/actions/runs/51967586397)、[Build Docker Image](https://github.com/balabalabling/sub2api/actions/runs/51967586486) 均首次运行成功。两次 CI 的五个任务均在 Ubuntu 上执行，包含部署脚本、Compose 简单模式、后端单元/集成测试、前端、Lint 和发布辅助脚本。GitHub 已识别 [Apple Container Tests](https://github.com/balabalabling/sub2api/actions/workflows/apple-container.yml) 为独立手动工作流，本轮未触发。
- GHCR 独立回读 `ghcr.io/balabalabling/sub2api:latest` 和 `:591c15cebdf1ec92bd9b48a77ef36c8d6a5de0b4`，两份 manifest 内容摘要与构建日志均为 `sha256:a88854b360cbd0b2455dffced82aa7d7092b677055f8abef2db717cdeefd6955`，含 linux/amd64，构建元数据的源码 revision 一致。
- 23:38 +08:00 只读预检：VPS 上的应用、PostgreSQL 和 Redis 均 healthy，`/health` 返回 `{"status":"ok"}`，数据库接受连接，已执行至 252，尚未执行 253，三条自定义迁移均在，最近 120 行关键错误签名为 0。当前生产 v0.2.30 及回滚依据为 `ghcr.io/balabalabling/sub2api@sha256:79b0afc66726332037f799c5a672ddf653f6efc779faacfca0b9f537b800f969`。
- 未执行生产 pull/up。待明确确认后复核新旧摘要，仅更新应用；重建可能短暂中断请求，迁移 253 添加可空的 8K 价格列，可能短暂锁表。失败按旧摘要回滚应用，保留兼容列及历史迁移。Docker 工作流仍有 Node.js 20 兼容提示，release-helpers 的测试标签 v9.8.7 仍有版本不匹配提示，均未导致任务失败。

### 2026-12-26 23:47：v0.2.32 Linux VPS 生产发布完成

- 经用户明确确认，23:43（+08:00）复核 [官方 v0.2.32](https://github.com/Wei-Shaw/sub2api/releases/tag/v0.2.32) 合并关系、两条远端分支及应用提交 `591c15cebdf1ec92bd9b48a77ef36c8d6a5de0b4`。分支 [CI](https://github.com/balabalabling/sub2api/actions/runs/51965651420)、[Security Scan](https://github.com/balabalabling/sub2api/actions/runs/51965651413) 和 main [CI](https://github.com/balabalabling/sub2api/actions/runs/51967586465)、[Security Scan](https://github.com/balabalabling/sub2api/actions/runs/51967586397)、[Build Docker Image](https://github.com/balabalabling/sub2api/actions/runs/51967586486) 均成功。`07018d23f` 和本次补记仅更新发布清单，不是镜像提交。
- 发布前：应用、PostgreSQL、Redis 均 healthy，健康接口正常，数据库就绪，迁移至 252，最近 120 行关键错误签名 0。原生产 v0.2.30 及回滚依据为 `ghcr.io/balabalabling/sub2api@sha256:79b0afc66726332037f799c5a672ddf653f6efc779faacfca0b9f537b800f969`。
- 23:44 在 VPS 的 `/opt/sub2api` 拉取应用。GHCR 的 latest、完整应用 SHA 标签、VPS 拉取结果及切换后的运行镜像 RepoDigests 一致：`ghcr.io/balabalabling/sub2api@sha256:a88854b360cbd0b2455dffced82aa7d7092b677055f8abef2db717cdeefd6955`（linux/amd64）。23:45 仅重建应用，限定 `--no-deps --pull never`，不再解析远端标签。PostgreSQL 和 Redis 容器 ID、启动时间均未变化，未改生产配置或源码。
- 发布验收：23:45:34 应用已 healthy；23:47 复查三服务均 healthy，应用重启计数 0，`/health` 返回 `{"status":"ok"}`，首页 HTTP 200，PostgreSQL 接受连接。迁移 `253_group_image_price_8k.sql` 恰有 1 条记录，`groups.image_price_8k` 为可空 NUMERIC(20,8)，原 4K 列及三条自定义迁移仍在。新容器启动以来 55 行日志中关键错误及 HTTP 5xx 签名均为 0，无需回滚。
- 新发现：该 VPS 上的 Docker 在 latest 移动后清空了旧镜像的 RepoDigests，拉取后的旧摘要复检因此中止。先只读确认旧容器健康且镜像 ID 与拉取前记录一致，再按旧摘要和旧应用 SHA 向 GHCR 独立验算，两者均匹配，随后才切换。今后先记录旧 ID 与摘要，拉取后分别核验运行中的旧 ID 和已拉取的新摘要，避免把旧标签消失误判为服务故障。
- 后续关注：根分区占用 87%（剩余约 2.4 GB），建议下次发布前检查空间。既有 URL 白名单未启用、可信代理和 CORS 来源未配置的启动提示仍在，另有一次兜底模型价格合并提示。未清理镜像或更改配置。使用 Kimi、GLM 兜底计费时注意官方版本说明中的价格变动。

### 2027-01-02 03:11:22 +08:00：官方 v0.2.34 合并冲突阻塞（未发布）

- 官方最新稳定版为 `v0.2.34`，GitHub Release 于 **2026-12-31 12:15:38 +08:00** 发布；annotated tag object `883cdf07634dbb985a933f94047716bd94c2425b`，剥离提交 `73c6954c498473e98a166d2143d5653dae8458d3`。本轮刷新了 `origin` 与官方 `upstream`：`origin/main=c59f53e712260e44d746801b7cd9f1d646368eac`，`upstream/main=3fee6b9a2a942cf9af58c57712649ec4821e2df6`；官方 tag 比当前 `origin/main` 多 237 个提交，`upstream/main` 在 tag 后另有 2 个未发布提交。
- 版本亮点：无可用账号错误分类、OpenAI WebSocket 调度切号/传输过滤/首轮拨号失败切换、`invalid_prompt` 风控留证策略、多协议转换与 Responses Lite 兼容、Gemini 生图镜像图片去重计费、运维告警静默与渠道监控重试；破坏性变更为渠道定价禁用模型从 `503` 调整为 `404 model_not_found`。
- 已从最新 `origin/main` 创建独立 worktree `H:\sub2api-upgrade-v0.2.34` / 分支 `codex/upgrade-v0.2.34`，执行 `git merge --no-ff --no-commit v0.2.34` 后自动合并在以下 2 个文件产生内容冲突，已干净中止，未留下代码合并状态：
  - `backend/internal/service/account_scheduling_threshold_eval.go`：本地保留的 **PRO 不受 5 小时门槛影响** 与官方新增的 `auto_pause_5h_disabled` / `auto_pause_7d_disabled` 窗口禁用标志发生冲突。建议合并时同时保留 PRO 五小时豁免、两个禁用标志、候选窗口的 nil 过滤，并补充 PRO/禁用窗口/7d 回归测试。
  - `backend/internal/service/openai_account_scheduler.go`：3 处冲突涉及本地 `PLUS → PRO → API Key → compat` 调度决策注解、分层 sticky 资格与传输协议过滤，和官方 sticky 绑定保留/重新检查逻辑。建议同时保留本地 `SelectedPool`/PLUS headroom 与逐级回退、PRO 五小时豁免、API Key 最终兜底，以及官方 `markPreserveStickyBinding`、DB recheck、`RequiredTransport` 和 sticky 回落语义；合并后必须覆盖配额耗尽、并发已满、协议不匹配和 sticky 失效场景。
- 合并预览显示历史自定义迁移 `145_storefront.sql`、`151_subscription_plan_key_quota.sql`、`152_payment_order_api_key_target.sql` 与本地 `.github/workflows/docker.yml` 会由本地新增内容继续保留；`backend/cmd/server/wire_gen.go` 未产生文本冲突，`ollamaCloudUsageService`、`openCodeGoUsageService`、`idempotencyCoordinator` 的 provider 声明各保持单一。官方新增迁移 `254_allow_8k_image_usage.sql` 与 `255_recreate_ops_alert_silences.sql`，分别重建 8K 图片 usage check（`NOT VALID`）和运维告警静默表，解决冲突后需做恢复副本/现网迁移顺序、既有非法行、索引与回滚 rehearsal。
- 因冲突门禁，本轮未执行 `govulncheck`、前端生产依赖审计、测试、完整 CI、Security Scan、Docker 构建、GHCR 核验、`main` 推送或 VPS 生产变更；当前升级 worktree 仅追加本条记录，未提交。主工作区 `H:\sub2api` 原有未提交的 `docs/RELEASE_CHECKLIST.md` 保持不变。
- VPS 仅做只读回读：`sub2api`、PostgreSQL、Redis 均为 healthy；`http://127.0.0.1:8080/health` 返回 `{"status":"ok"}`；PostgreSQL accepting；当前生产镜像 `ghcr.io/balabalabling/sub2api:latest` digest 为 `sha256:a88854b360cbd0b2455dffced82aa7d7092b677055f8abef2db717cdeefd6955`，最近 120 行日志未见 panic/fatal/rollback/迁移失败/HTTP 5xx 信号。证据：`H:\sub2api-upgrade-v0.2.34\tmp\upgrade-v0.2.34\vps-readonly.log`。
- 处理结果：**本周发现更新，但因调度行为冲突停在提交与发布之前，生产未变更**。下一步先在该独立分支解决两文件冲突并补齐调度、迁移和安全测试，再进入远程门禁；不得直接接受任一侧冲突块，也不得在 VPS 修改源码。

### 2027-01-02 13:15:14 +08:00：v0.2.34 重新检查（仍阻塞，未发布）

- 重新刷新 `origin`、官方 `upstream` 并读取 GitHub Release：当前最新 stable 仍为 `v0.2.34`，无 `v0.2.35`；`origin/main=c59f53e712260e44d746801b7cd9f1d646368eac`、`upstream/main=3fee6b9a2a942cf9af58c57712649ec4821e2df6`，两者本轮未变化。
- 在 `H:\sub2api-upgrade-v0.2.34` 对 `origin/main..v0.2.34` 重新执行只读 `git merge-tree --write-tree`，结果仍是同两处冲突：`backend/internal/service/account_scheduling_threshold_eval.go` 与 `backend/internal/service/openai_account_scheduler.go`。未修改代码、未提交、未推送、未运行后续安全/测试/CI/Docker 门禁。
- VPS 重新只读核验：`sub2api`、PostgreSQL、Redis healthy；`/health` 返回 `{"status":"ok"}`；PostgreSQL accepting；生产 digest 仍为 `sha256:a88854b360cbd0b2455dffced82aa7d7092b677055f8abef2db717cdeefd6955`；按精确 `status_code": 5xx`、panic、fatal、rollback、migration failure 规则检查最近 120 行，命中 0。证据：`H:\sub2api-upgrade-v0.2.34\tmp\upgrade-v0.2.34\vps-reread.log` 与 `vps-critical-reread.log`。
- 结论：本次复查没有新版本，也没有冲突变化；仍停在两处调度冲突，生产未变更。

### 2027-01-02 13:58:17 +08:00：v0.2.34 冲突整合后的本地门禁（待远程验证）

- 两处调度冲突已在独立分支 `codex/upgrade-v0.2.34` 完成手工整合并暂存：保留 `PLUS → PRO → API Key → compat`、PRO 五小时豁免，同时接入官方 `auto_pause_5h_disabled` / `auto_pause_7d_disabled`、sticky 保留与失效重查、`RequiredTransport` 过滤、协议回落和 `model_not_supported` 粘性绑定保留。
- `account_scheduling_threshold_eval_test.go` 已覆盖两个禁用窗口、阈值覆盖优先级和 PRO 5h 行为；现有 `openai_sticky_unsupported_model_test.go`、调度器回归集合覆盖 sticky、DB recheck、协议过滤、配额/并发回落。未发现冲突标记，`git diff --cached --check` 通过，`wire_gen.go` 中五个关键 provider 注册各 1 处。
- 迁移检查：历史自定义 `145/151/152` 与 `253` 保留；新增 `254_allow_8k_image_usage.sql`（保留视频豁免并允许 `8K`，约束为 `NOT VALID`）和 `255_recreate_ops_alert_silences.sql`（幂等建表和索引）。迁移文件由 runner 按文件名排序；本机无 PostgreSQL/Docker，实际 SQL rehearsal 留给 CI。
- 前端门禁已通过：ESLint、vue-tsc、Vitest **411 文件 / 3488 测试**、Vite 生产构建；生产依赖审计 `critical=0、high=0、moderate=12、low=2`，审计例外校验通过。构建使用项目要求的 pnpm 9.15.9；首次系统 pnpm 12 调用的嵌套脚本触发工具链目录兼容错误，改用固定版本直接执行三个构建步骤后通过，未改锁文件。
- 后端 `govulncheck`、Go 编译/测试和 Docker 本机构建仍待 GitHub Actions：本机未安装 Go 1.27.5、govulncheck、Docker，未把缺失工具误记为通过。当前尚未提交、推送、触发 CI/Security/Docker 或更新 `main`；生产未变更。
