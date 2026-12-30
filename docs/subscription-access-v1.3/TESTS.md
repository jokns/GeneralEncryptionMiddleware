# v1.3 测试记录与验收边界

**结论为部分通过，待集成验收。** 本报告记录隔离工作区实际执行的测试。无线上流量、正式账号、生产配置、真实设备或签名发布。六个草稿 PR 不应据此自动放量。基线和链接见 [README](README.md)。

## 可复现结果

运行环境为 Linux x86_64、PHP 8.4.29、PHPUnit 11.5.58、SQLite、MariaDB 11.8.9、Redis 7.4.2、Go 1.24.6、Flutter 3.38.9、Dart 3.10.8、Rust 1.101.0。客户端使用测试依赖与合成资源，构建有既有警告。下列 SHA 是包含代码的提交，文档提交在其后。

| 仓库与代码版本 | 运行结果 | 覆盖范围 |
|---|---|---|
| v3board 37992f6 | PHPUnit 118 项全部通过，1376 断言，0 跳过 | SQLite 真实 ServerService、控制器、ClashMeta 输出，原 NEXTIN 测试与新 V2 互操作 |
| 网关 c9139da | Go proxy 三项测试通过，HTTP 合成联调通过，编译成功 | 直连与受信地址解析、头清理、签发分支、原始请求和响应 |
| SSP e4b6e39 | access、access_policy、access_sessions、link-cleanup、device-sessions、node-subscriptions、node-visibility 通过 | Redis 签名和兑换、设备轮换与撤销、节点可见性、原输出回归 |
| XB 插件 f3cb92c | 观察测试及 ZIP 校验通过 | 模拟钩子，开关不修改列表，UA 与身份交集、未知资源 |
| Atlas 1.0 131b569 | 选定 Flutter 套件 1463 通过，1 跳过。另复跑 SSP 套件 177 通过，不重复计数 | Cookie、设备、代理、临时订阅、配置与网关请求，增量 Dart 分析通过 |
| Atlas 2.0 e95f094 | 5 个 Rust 库共 1997 通过、6 忽略，CLI 和 OpenWrt 共 307 通过、13 忽略，TypeScript 构建检查通过 | 配置、面板、FFI、订阅、容灾、路由器与命令行共享逻辑 |

### 权限、缓存和协议

- V3 与 SSP 分别运行 4 全局 × 5 单项 × 8 掩码 × 3 身份 × 2 UA，共各 960 组服务级判定。含同 ID 不同协议、重复迁移、缺行、越界掩码、关闭和名单外保持隔离、观察模式拒写、解除限制确认、受限外部源刷新判断。SSP 的位 2 仅为通用函数测试，无 NEXTIN 签发能力。
- VIP2 样本 A 到 G 对应 7、3、1、2、4、0、7，G 属于 VIP3。V3 官方上下文渲染 A/B/C，普通伪装 Atlas UA 渲染 A/E。交替请求不串集。新增 UA 不匹配后普通仅剩 E，流量耗尽后无节点。官方上下文在此测试中注入，签票兑换另测。
- 实际注册的 V3 订阅路由与 Client 中间件配合一次性凭据。错误目标证明返回 401，未消费 OTP。合法证明使用完整查询，进入 NEXTIN 位 2，消费一次，返回 V2 类型，临时测试密钥和独立 pyhpke 0.6.5 接收端解密后节点为 A/B/D。原有版本、缺字段、密钥未配与兼容回归通过。没有连接 NEXTIN 官方应用。
- 网关向量由 Go 生成，经 PHP 和 Redis 实测对端不符、时间超窗、修改 IP、Cookie、URI、正文、重复 nonce 均不授予权限。严格下载缺网关拒绝，有效票可并发重用，版本撤销后拒绝，缩短后的测试重试窗到期拒绝。Redis 测试使用专用实例和合成授权回调。
- 实际 Go 网关进程 → PHP 内置测试路由 → SSP PanelAccess::boot → Redis。合成登录 2 次，原生无 Origin、浏览器保留 Origin，两条 Set-Cookie。续期 1 次，表单 id/refresh/next 保留。取票 1 次，六个并发客户端同票下载，查询转义保持且下载不带 Cookie。合作 API 隔离检查 1 次。PHP 测试路由串行处理，不能代表多实例并行压力测试。
- 本地 Chromium 读取七个模拟节点，完成策略预览、确认保存、角色和等级切换并核对套餐不足与暂停提示。使用真实 HTML 与 SQLite 管理服务，管理员身份由测试夹具提供，未走站点登录。原浏览器截图见 [后台手册](ADMIN.md)。
- 设备授权测试覆盖原表结构、轮换、旧值失效、稳定授权 ID、按用户/设备撤销、管理员与跨站校验、已有 IP 绑定及关停。未在真实旧库执行升级。传统 Cookie、设备登录和 Redis SID 在完整面板上的联动仍需实测。

### IP 证据

| 场景 | 输入或上一跳 | 预期及实际 |
|---|---|---|
| 回环 HTTP | TCP 127.0.0.1，携带伪造的 XFF、CF、内部地址 | Go 清理后 PHP peer 和来源均为 127.0.0.1 |
| Go 映射 IPv4 单测 | IPv4 映射 198.51.100.2 | 归一为 198.51.100.2，忽略外来 XFF |
| 受信内部代理单测 | 192.0.2.1，单个 X-Edge-IP | 198.51.100.1。端口、列表、重复、缺失均判未知 |
| 受信 CF IPv6 单测 | 测试网段 2001:db8::/48 | 读取单值 2001:db8:1::32 |
| Go 到 PHP 向量 | 传输对端 127.0.0.1，签名地址 198.51.100.2 | 通过。篡改或错误对端拒绝 |
| V3、SSP、XB 实站 | 未提供实际 TLS、CDN、NAT 与两个已知公网出口 | 未测，不能据此认定真实用户 IP 已端到端还原 |

### 数据库补测

- 首次 SQLite 环境的 PHPUnit 记录为 118 项、1012 断言、14 跳过。补齐 pdo_mysql、phpredis 和只监听独立 Unix 套接字的 MariaDB 后，开启独立 Redis 与 V2 互操作复跑全套。最终 118 项全部通过，包括原风控和流量重置集成测试。
- V3 和 SSP 各建空白测试数据库。两个 subscription_access.sql 与 SSP device_sessions.sql 连续执行两次成功。SSP 原 link-cleanup.php 的预览、互斥锁、有效期边界、删除计数和幂等复跑通过。
- 新增 test/access_sessions.php 使用真实 Eloquent、SSP 原会话驱动、MariaDB 临时表、Redis 和合成凭据。验证管理策略事务及审计、同名 UA 不提升身份、套餐和组筛选、全部 getSubinfo 条目的同票路径和 Clash 参数。两台设备分别取票，重复提交相同续期对恢复同一结果，轮换前的票据仍有效。撤销其中一台后该票被拒，另一台继续有效。传统 Cookie、Redis 驱动分别登录态取票并通过 Auth::logout 确认失效。本项使用服务调用和已验证测试向量，未替代完整 HTTP 登录。

## 复跑命令

命令在对应仓库根目录运行。PHP 面板先安装各自锁文件中的测试依赖。新建独立临时 Redis，示例端口 16518，严禁指向业务库。Go 与 SSP 仓库为同级目录。网关测试脚本仅启动本机两个短时进程，使用合成数据。端口 18353、18354 需空闲。

```bash
# 仅限无业务数据的本机一次性数据库，先建 ssp_test 库并启动隔离 Redis
# V3 的既有集成测试需要该实例本地 root 可创建与回收临时测试库
export GUARD_TEST_MYSQL_SOCKET=/path/to/disposable/mysql.sock
export TRAFFIC_TEST_REDIS_PORT=16518 TEST_REDIS_PORT=16518
export LINK_TEST_SOCKET="$GUARD_TEST_MYSQL_SOCKET" LINK_TEST_DB=ssp_test LINK_TEST_USER=root
# V3Board，在独立 Python 测试环境安装可选互操作依赖
python3 -m pip install pyhpke==0.6.5
php -d zend.assertions=1 tests/access_policy.php
TEST_NEXTIN_INTEROP=1 php vendor/bin/phpunit

# GeneralEncryptionMiddleware
ACCESS_VECTOR="$PWD/../vector-test.json" go test -count=1 ./...
TEST_REDIS_PORT=16518 bash tests/contract.sh
go build -o gateway .

# SSPanel-Metron-Next
TEST_REDIS_PORT=16518 php -d zend.assertions=1 test/access.php ../vector-test.json
php -d zend.assertions=1 test/access_policy.php
php -d zend.assertions=1 test/access_sessions.php
php test/link-cleanup.php
php test/device-sessions.php
php test/node-subscriptions.php
php test/node-visibility.php

# xb-plugins/SubscriptionAccess
php -d zend.assertions=1 tests/observe.php
(cd packages && sha256sum -c SHA256SUMS)

# atlas-app，在测试副本按原脚本准备测试资源
flutter pub get
bash scripts/prepare_assets.sh inject-shards
flutter test --no-pub --reporter expanded test/services/sspanel_metron test/services/proxy test/services/panel_session_test.dart test/services/sspanel_auth_exception_test.dart test/services/token_service_sspanel_expiry_test.dart
flutter build bundle --debug --no-pub

# atlas-app-20/core
cargo test --locked -p proxy-panel -p proxy-config -p proxy-ffi -p proxy-subscription -p proxy-resilience --lib
cargo test --locked -p proxy-cli -p proxy-openwrt
cargo build --locked -p proxy-cli -p proxy-openwrt
# atlas-app-20/app-manager/web
pnpm install --frozen-lockfile --ignore-scripts
pnpm exec tsc -b
```

首次 Flutter 测试缺少测试资源，准备合成资源后复跑通过。依赖解析曾调整 6 个版本，未提交锁文件改动，严格锁文件环境仍需在目标构建机复核。1.0 交付 Flutter 调试资源包，不能直接安装。2.0 交付 Linux x86_64 调试 CLI 和 OpenWrt 程序，未烧录路由器。网关交付 Linux x86_64 测试二进制。XB 插件 1.0.0 ZIP 的 SHA256 为 fbd8356e7ffe8141ccb476b9134ca5e7fc5854bf37e9ec0900a09298d245ed10。交付包 SHA256SUMS 提供其余校验值。未使用发布签名。

## 未通过实站验收的工作

| 范围 | 下一轮应验证的条件 |
|---|---|
| 数据库和旧用户 | 目标 MySQL 版本和历史数据量下的迁移、真实锁竞争、缺设备表、老会话升级、完整账密与二步验证、定时任务调度和备份恢复 |
| 设备与重试 | 真实轮换丢包、并发续期、登出竞态、后台撤销、历史 Redis SID 在原驱动之外被删除、重新登录恢复，逐操作计数防止乘法重试。现有 SID 指纹和 TTL 不能证明外部直接删键会即时失效 |
| 传输和缓存 | 多实例 Redis 中断、回源 TLS、WAF、挑战页、跨域重定向、全部镜像、冷启动、断网重启、配置切换飞行中响应、TTL 换票、真实 CDN 缓存隔离和 304、设备离线旧快照 |
| 节点及模板 | 所有真实协议格式、动态组、订阅提供者、自定义脚本、原外部源集合、合作 iOS 接口、真实计费和节点后端 IP。当前样本不能覆盖任意部署模板和客户端本地覆盖项 |
| 管理和回退 | 两套管理端实站会话及 Origin、并发修改、备份还原、撤回分发配置、全部旧版本程序和缓存切换。预览只模拟可用输入，基础权限阶段排除项的逐节点审计未穷尽 |
| XBoard | 仅只读核对 d826a3b 与独立模拟测试。需要真实安装、启停、失败升级、卸载、缓存残留及 NodeExt、RouteNotice、RiskCenter、AdaptiveSubscription、SubscriptionPreview、BurnAfterRead 共存测试。缺少统一拦截点，不能批准专属节点或官方签票 |
| 客户端 | Atlas 1.0、2.0 移动与桌面包、CLI/OpenWrt 实机，NEXTIN 真机，XB 双代完整契约、真实远程配置导入导出、平台安全存储和独立紧急关闭。严禁直接采用测试密钥或将本报告当作签名发布许可 |

每项验收应保存脱敏的期望值、实际值、版本、请求计数、判定结果与负责人。命中泄露、错误回退、旧登录失效或真实 IP 聚集，按 [回滚步骤](OPERATIONS.md) 立即冻结该站。未执行生产部署、自动合并或远程开关切换。
