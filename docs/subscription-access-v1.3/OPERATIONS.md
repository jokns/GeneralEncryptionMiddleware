# 隔离安装、升级、切换与回退

以下命令供测试副本使用。六个 PR 均处于评审阶段。没有执行生产操作。开始前先阅读[验收缺口](TESTS.md)，任何专属资源泄露、旧登录异常、来源异常聚集、合作客户端结果变化都应停止扩大范围。

## 一、备份与依赖

保留每站原版本、数据库一致性快照、套餐与节点组、UA 白名单、外部源、原订阅域名及镜像、密钥版本、远程配置、CDN、Nginx 和可信代理配置。备份加密并限制读取，不能进入仓库。分别记录各站成功率、登录与续期错误、401/403、空节点率、V2 成功率及 p95 延迟。下例中 MYSQL_LOGIN 为已存在的 MySQL 登录配置，DB 为测试库名。先确认当前仓库分支和数据库。

```bash
git status --short --branch
umask 077
mysql --login-path="$MYSQL_LOGIN" "$DB" -e 'SELECT DATABASE(), VERSION()'
mysqldump --login-path="$MYSQL_LOGIN" --single-transaction --routines "$DB" > "$BACKUP/site-before.sql"
nginx -t
```

两个 PHP 面板各用自己的数据库和 Redis。按各仓库锁文件准备 PHP 扩展、Composer 依赖、原站配置与加密密钥。使用支持 EVAL、NX 和毫秒过期的 Redis，禁用淘汰，所有同站实例同步时钟。确保站点 ID 唯一且固定，选择小写字母、数字和连字符，最长 64 位。不同站点不用同一 HMAC、AES、NEXTIN 密钥。安装前保留独立旧站访问地址。没有站点配置时不需要新表。配置站点后即使 off 也要保留表，以阻止回退时开放专属资源。

## 二、按站安装

### V3Board

在 v3board 根目录执行。表名是固定的 subscription_access 和 subscription_access_log，不带 v2_ 前缀。先核对是否有同名异构表，IF NOT EXISTS 不会修复错误结构。

```bash
composer install --no-interaction --prefer-dist
mysql --login-path="$MYSQL_LOGIN" "$DB" < database/subscription_access.sql
php artisan config:clear
php artisan route:clear
php artisan route:list --path=subscription-access
```

将 [V3 示例](examples/v3.env.example) 中的键合入测试站 .env。不要替换整个文件。改完配置重新清理或重建配置缓存并重载应用进程。原 NEXTIN 密码、控制器密钥、原 UA、订阅路径、OTP 模式保持不变。严格下载和强制响应加密分别控制。前者仅在所有地址走已验证网关后开启，后者要求原 SubscribeEncryptService 配置完整且各端能解密。路径加密不代表响应加密。V2 沿原入口使用原始 URI。

### SSP

在 SSPanel-Metron-Next 根目录执行。保留原设置、设备授权和链接清理计划任务。

```bash
composer install --no-interaction --prefer-dist
mysql --login-path="$MYSQL_LOGIN" "$DB" -e "SHOW TABLES LIKE 'atlas_devices'"
mysql --login-path="$MYSQL_LOGIN" "$DB" < sql/subscription_access.sql
```

旧站如需启用原设备功能且缺表，备份后单独执行以下原迁移。已有设备表先对比列、索引和过期时间。不要清空授权或重置用户密码。保留原 deviceSessions、deviceAccessDays、deviceRefreshDays 和 enable_login_bind_ip 设置。数据库未就绪时先保留旧登录，等设备协商通过后再做网关测试。

```bash
mysql --login-path="$MYSQL_LOGIN" "$DB" < sql/device_sessions.sql
```

将 [SSP PHP 数组](examples/ssp.php.example) 合入 config/.config.php，避免重复 PHP 起始标签。确认 app/envload.php 没有将数组覆盖为字符串，baseUrl 与浏览器 Origin 同源，authDriver 对应实际 cookie 或 redis。核实 subscription_ua、hide_from_list、link 时间列与当前基线一致。重载 PHP-FPM 后先用旧包检查登录、二步验证、设备轮换、传统会话和普通临时链接。iOS 合作接口不走此网关。SSP 新票始终严格。

### 网关

每个站点、面板各运行独立实例，先在隔离网络验证。根目录构建。用密钥管理器生成 32 字节随机 HMAC 密钥并编码为 64 位十六进制，在面板 keys 和网关 ACCESS_SECRET 填写同一个值。客户端 AES_KEY 单独设置为 16 个可打印 ASCII 字符。示例中的值均需替换。不要把 HMAC 密钥下发到客户端。

```bash
go test -count=1 ./...
go build -trimpath -o ./gateway .
# 在独立测试目录通过受限环境变量或 .env 设置后运行
./gateway
```

参考[实例环境](examples/gateway.env.example)。ACCESS_PANEL 留空为原模式。SSP 专用进程在接入测试客户端前必须明确设置 ssp，此时跳过 API_PREFIX，BACKEND_API_URL 只在此处包含原站子目录。V3 设 v3，API_PREFIX 默认 /api/v1，订阅标记默认 /sub，用于区分 API 与完整订阅路径。自定义静态入口按实际方法与路由填写 ACCESS_ROUTES，例如 GET /custom-sub。不要泛化通配。实例监听端口必须由防火墙或容器网络限制。保持原始表单、多个 Set-Cookie、Cookie 作用域和原生请求无 Origin 的行为。不能给原生端补 Origin，也不能删除浏览器 Origin。

轮换时先在面板同一 gateway ID 下加入新 kid，检查全部实例已同步，再逐实例切换签名端。最后一次旧签名起至少保留 121 秒并确认在途请求结束，再移除旧键。紧急撤销直接去掉泄露键，另对相关用户撤销已签票据。禁止为应急降低为公共入口。

### XB

只读参考版本 d826a3b。插件位于 xb-plugins/SubscriptionAccess。进入 packages 执行 sha256sum -c SHA256SUMS，检查压缩包后由插件管理器上传、安装并启用。配置 site，再打开 observe。policy 接受 none、ua、identity、both，overrides 例为 `{"ss:1":{"policy":"both","ua":["Demo"]}}`。移除条目恢复继承。subscription_access_shadow 表只供独立影子样本，缺少映射计 unknown。严禁把真实专属节点放进核心公开池。管理器停用后可卸载，保留影子表。安装器版本约束不代表该范围已验证。

## 三、真实 IP 和反代

| 测试拓扑 | 边界与配置 | 预期来源 |
|---|---|---|
| 直连 | 测试客户端 → Go → 隔离 PHP 回源。两个 CIDR 列表留空。仅限隔离回环实验，公网必须由 HTTPS 入口终止 TLS | TCP 对端，忽略外来 XFF |
| 同机 | 客户端 → Nginx TLS → 127.0.0.1 的 Go → 独立回源。使用 [location 示例](examples/gateway-location.conf)，Go 的 ACCESS_PROXY_CIDRS=127.0.0.1/32 | Nginx 覆盖的 X-Edge-IP |
| 跨机 | 入口机 → 受保护网络或认证 TLS 隧道 → Go → HTTPS 专用源站。示例 Go 地址 192.0.2.11，入口机 192.0.2.10，Go 仅信任 192.0.2.10/32。参阅[回源示例](examples/private-origin.conf) | PHP peers 填 PHP 实见 Go 的单个地址，如 192.0.2.11 |
| Cloudflare 多跳 | 受控域名 → Cloudflare → 验证回源的边缘 Nginx → Go → 面板。仅允许官方当前 IPv4/IPv6 回源段和本站认证入口，边缘用 CF-Connecting-IP 还原，再覆盖 X-Edge-IP | 该次边缘观测的公网出口 |

若 Cloudflare 为 Go 直接且已隔离的上一跳，才维护 ACCESS_CF_CIDRS 并读取单值 CF-Connecting-IP。不得同时把同一代理加入两组。多层自建反代在最外层清除用户声明，内部各层仅追加已验证上一跳。使用 Nginx real_ip_header X-Forwarded-For、real_ip_recursive on 和逐项 set_real_ip_from 从右向左剥离。Cloudflare 专用入口使用 real_ip_header CF-Connecting-IP，限定来源并拒绝缺失、重复或非法值，不能把代理地址当客户输出。先更新官方地址列表并检查差异，再用 nginx -t 验证。示例网段仅作说明，禁止复制为信任范围。

V3 的 trusted_proxies 仅接受具体 IP，禁止填 CIDR 或全网。已由 PHP 验签还原的入口不再二次还原。SSP 需对照 Slim 请求与 REMOTE_ADDR。XB 核心早期代理和限流在插件之前，必须由站点核验。所有面板的公开直连入口应丢弃外部 X-Gateway-* 和伪造代理头，独立回源保留原始 REQUEST_URI 和网络对端。反代不能改写签名查询、缓存订阅、自动重放 POST 或跟随 30x。关闭包含 URI 和凭据的访问日志，同时核查错误日志、APM、CDN、浏览器记录与备份保留期。

检查 nginx -T 的私有输出、监听端口、容器 NAT 和时钟状态。每站分别用两个已知出口比对边缘、Go、PHP、登录审计、订阅日志和风控计数，核对 IPv4/IPv6、代理更新、切网和同 NAT 多设备。只保留脱敏地址和短期关联标识。unknown、签名失败、异常 503、单 IP 聚集或误封须停测检查上一跳与头覆盖。无法还原 VPN 之前的地址。节点后端在线 IP 不受 HTTP 来源还原控制。

## 四、客户端与放量顺序

1. 两代客户端用 [关闭示例](examples/ssp-off.json) 和 [开启示例](examples/ssp-on.json)。只合并 middleware 子树，保留同级 subscription.sources 和业务字段。示例中的空列表不应覆盖现有配置。issuerUrls 是补充的必填授权映射，填本账号真实 HTTPS 逻辑面板前缀。gatewayUrls 仅放同站 API 网关，subscriptionGatewayUrls 仅放同站下载网关。pathPrefix 与网关一致，key 仅为路径密钥。旧全局开关不会开启 SSP 新通道。独立 OSS 或配置通道必须能在网关离线时关闭功能。
2. 两个面板先 off 且 issue=false。按[后台手册](ADMIN.md)清点历史资源。observe 仅比对，不改写策略。启用测试网关并验证旧包、配置关闭、配置缺失和未入名单的请求。对镜像、重定向、跨站 Cookie、登录、设备续期、换票、主备下载逐项验收。
3. 通过上述检查后仅在测试副本切 gray，users 使用整数 ID，仅测试账号开启客户端专属配置。先验证普通链路，再打开 issue。V3 严格下载与响应加密分开验证。NEXTIN 继续使用原域名和 URI。对照模板、UA、节点数量与主备实际结果。原站控制台和发布人员负责远程开关，本次没有改动远程配置。
4. 在所有未验项关闭前不进入 enforce。每次放量保留旧入口、兼容验证和旧配置快照。发现越权、旧用户异常、设备误清或签名失败立即冻结。

## 五、回滚演练

- 冻结扩围及策略写入，导出当前映射和审计。先在旧系统的原生权限组隔离或隐藏所有非 7、暂停、外部源和新模板资源，检查所有备用路径及缓存。旧版本无法理解新表，不能直接还原旧代码、删表、清空 site 或切换数据库。
- 通过独立配置通道关闭两代客户端中间件。继续服务尚未获取配置的设备，确认切回。停止签发时设 issue=false，保留当前验证模式和网关至在途票据过期或主动撤销。默认窗口 300 秒，最大 1800 秒。若有泄露，优先撤销并隔离资源。
- 面板模式切 off，保留 site、数据库和原 UA。刷新配置缓存，清理边缘、主备和测试机旧快照。复查普通、NEXTIN、官方拒绝、旧版客户端、设备续期和原订阅。确认安全后才退出专用网关并恢复旧代理配置。XB 在管理器关闭观察即可，复核其他插件输出。
- 若必须回退程序，使用以下命令在新目录准备上一个已批准构建，按原发布流程在测试副本演练。保留原数据库及审计，不以整库还原覆盖在途订单。重新启用前复核新旧资源 ID、权限和密钥版本。

```bash
mysqldump --login-path="$MYSQL_LOGIN" --single-transaction "$DB" subscription_access subscription_access_log > "$BACKUP/policies-before-rollback.sql"
git worktree add --detach "$ROLLBACK_DIR" "$PREVIOUS_APPROVED_SHA"
nginx -t
# 仅 V3Board 在已恢复配置的应用目录内执行
php artisan config:clear
php artisan route:clear
```
