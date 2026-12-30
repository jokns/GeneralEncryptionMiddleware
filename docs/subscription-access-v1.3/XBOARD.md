# XBoard 独立订阅节点池 1.1.0

适用基线为 Xboard-master 的 d826a3b。配套草稿为 [独立插件 #3](https://github.com/jokns/xb-plugins/pull/3)、[Go 网关 #1](https://github.com/jokns/GeneralEncryptionMiddleware/pull/1)、[Atlas 1.0 #20](https://github.com/jokns/atlas-app/pull/20)、[Atlas 2.0 #101](https://github.com/jokns/atlas-app-20/pull/101)。本章取代早期交付材料中 XB 仅限观察的说明。1.0.0 是历史观察包，新增独立池使用 1.1.0。四个仓库的改动都可在原 PR 审阅，未修改 XB 核心、vendor 或其他插件。

## 保护范围

普通池继续执行原生组权限、风控及旧插件逻辑。独立池只保存新资源。禁止把相同的专属地址、别名、凭证或配置同时放到 v2_server、NodeExt、外部订阅、应用模板、公开 API 或备用源。已有公开地址需先下线、轮换节点凭据和地址并清理缓存。安装本插件不会替已有地址保密。

| 入口 | 数据来源及限制 |
|---|---|
| 原短链、原订阅、原用户节点列表、应用配置、预览、RouteNotice | 保持原样。用户节点列表和应用模板直接读 ServerService，预组装数组能跳过 client.subscribe.servers。这些路径没有独立池读取逻辑 |
| user.subscribe.response | 只在经过网关认证的 GET /api/v1/user/getSubscribe 增加临时 xb_pool_url。保留 token、subscribe_url、响应结构、AdaptiveSubscription 的域名和原 burn 值。不会写回用户表 |
| 插件 GET /xb-access/oa1.加64位小写十六进制 | 独立路由先验签、校验票据与当前身份，再把原订阅令牌和已绑定的 burn 交给 ClientController::subscribe 一次。禁止外部查询串、Cookie 及 Authorization。请求固定为 clashmeta |
| 生成结果 | 核心和原插件只处理普通行。NodeExt 在前，RiskCenter 优先级 9999，原观察器 10000。合并时解析普通 YAML，按独立策略生成获准的代理对象，追加到第一个 select。无 select 时新增组并保留已有规则。重名、结构不兼容或授权复核失败即停止专属下载 |

管理器停用后，原生查询仍然读不到独立数据。独立池和影子表与核心共用数据库，独立池内容用 Laravel Crypt 加密。拥有应用密钥、数据库管理权或能执行任意 PHP 的插件属于受信代码。此方案不隔离已被控制的主机或同进程恶意代码。

## 安装与升级

1. 在隔离副本核对源码版本、已有订阅插件与可信代理链。备份原插件目录、插件配置、数据库、APP_KEY 和反代配置。安装依赖沿用面板，需可用的 Laravel 数据库、共享缓存锁、Sanctum、Symfony YAML 和插件管理器。多实例统一 APP_KEY、数据库、缓存、时间和插件版本。
2. 校验安装包。仓库在 SubscriptionAccess/packages 运行 `sha256sum -c SHA256SUMS`。XBoard 后台进入插件管理，上传 SubscriptionAccess-1.1.0.zip。新装时安装、启用，已有 1.0.0 时通过管理器升级。切勿只复制控制器文件。升级时保留影子配置，新增 sa_private_pool 和 sa_private_grants。确认数据库版本和文件版本一致，刷新路由缓存及常驻进程。
3. 按 [插件配置](examples/xb-plugin.json) 逐项填写，先保持 issue 关闭、pool_mode 为 off。site 每站唯一，仅小写字母、数字、下划线及连字符。observe、policy、overrides 仅控制历史影子统计。pool_mode 为 off、observe 时均无真实签票。要查看普通流量统计，另开 observe。gray 仅针对 pool_users 的整数 ID 数组，enforce 覆盖符合资格的账号。issue 是独立的签票和兑换总开关。
4. 在各面板实例非公开的 storage/app/xb-access.json 写入[信任配置](examples/xb-access.json)。仅允许运行账号读取。peers 填写面板实际看到的直接对端，origin 填已配置的 HTTPS 网关源，不带路径、尾斜杠、查询或用户信息。HMAC 密钥由 `openssl rand -hex 32` 单独生成。只在服务端配置，不交给客户端。切换密钥时先加新 kid，再滚动更换签名端，确认在途请求完成后撤销旧 kid。
5. 单独准备 XB 网关实例，参考[网关环境](examples/xb-gateway.env.example)和 [TLS 入口](examples/gateway-location.conf)。每站设置独立的 16 字节 ASCII AES_KEY，可由 `openssl rand -hex 8` 生成。它与 HMAC 密钥完全独立。准备好后才设置 ACCESS_PANEL=xb。配套客户端沿用 [apiSettings](examples/xb-client.json)，选 XBoard，填同一 AES 密钥、HTTPS 源与 /gw。保持原配置中其他字段。两代客户端的专属下载标记固定为 /sub。
6. 网关仅信任指定边缘地址。反代覆盖 X-Edge-IP，清除外来转发头，禁止重试、重定向及缓存。网关直连客户端时清空 ACCESS_PROXY_CIDRS。示例回环 HTTP 仅限同机隔离，跨机回源用 HTTPS。限制源站只接受可信入口，禁止公网直达 /xb-access/，关闭相关代理、面板、追踪和错误采集中的 URI、请求体及响应内容日志。保持 Laravel 在早期限流前已能解析真实 IP。插件要求该 IP 与签名完全相同，无法验证时停止签票或下载。
7. 在独立节点服务端配置获准用户的 UUID、计费、流量、连接限制和撤权同步。此插件只控制订阅下发，核心节点管理和流量上报不会自动接管独立服务器。完成节点端独立验证后再导入池，按下节灰度试用。不要在未配置节点端授权的情况下放量。

## 批量管理与预览

[示例池](examples/xb-pool.json)中节点默认暂停。在后台先保存 site 及 pool_policy，再从受控运维主机操作。CLI 位于 XB 根目录。传入完整 JSON 数组，避免把地址及密钥写入命令行或项目仓库。

```bash
php artisan subscription-access:pool xb-demo < pool.json
php artisan subscription-access:pool xb-demo --preview=17 --ua='Atlas/2.0' < pool.json
php artisan subscription-access:pool xb-demo --apply < pool.json
php artisan subscription-access:pool xb-demo --revoke=17
```

第一行只校验。第二行基于现有用户模拟身份有效时的组、套餐、用户、策略和 UA 条件，只显示 ID、生效模式和原因。预览不替代登录、流量、实时风控及节点端连通性检查。第三行全量替换并更新修订号，旧票失效，空数组清空本站池。修改前保留加密备份。第四行按用户撤销该面板的所有独立池短票。如需持续禁用，先调整资格或移出灰度名单以防重新签发。

- 每行必填唯一 id、name、type、host、port、groups、enabled。组不能为空。plans、users 省略表示不额外限制，空数组表示无人可用。最多 2000 行。支持基础 Trojan、VMess、VLESS 的 TLS 配置以及 SS 的 aes-128-gcm、aes-256-gcm、chacha20-ietf-poly1305。TLS 节点可指定 sni。UUID 在渲染时从当前用户读取。
- pool_policy 与运行模式独立。节点 policy 默认 inherit。identity 要求网关身份及资源权限，both 再叠加 UA。ua 数组内任一关键词不区分大小写命中即可，空数组无需额外匹配。仅 ua 或 none 的专属行暂停，不能变成普通行。批量恢复继承可删除对应行的 policy 后重新校验并替换。
- 审计中的 paused、group、plan、user、protected、ua 对应暂停、权限组、套餐、用户、保护性停发及 UA 不匹配。subscription_access.denied 记录失败状态。不要把真实链接粘贴到工单。
- 配好后将示例中拟开放的 enabled 改为 true。后台先设置 pool_users、pool_mode=gray，最后勾选 issue。验证指定账号和对照账号后才考虑 enforce。未配置的旧客户端、普通第三方和 NEXTIN V2 继续使用原订阅。没有给 NEXTIN 增加专属身份适配。

## 维护者契约

客户端先走原加密 getSubscribe，使用 XBoard 原生 Bearer 会话。网关只给两个精确 GET 路径签名。插件按四字节大端长度逐字段验 HMAC-SHA256，顺序为 Version、Id、Kid、Site、Client-IP、Source、Time、Nonce、Method、原始请求 URI、正文摘要、Authorization 摘要、Cookie 摘要、IV、xb、UA 摘要。摘要采用 SHA-256 小写十六进制。允许时钟偏差 60 秒，唯一键防止 nonce 重放。服务器证明来自可信网关，不能证明某一台硬件或安装包未经修改。客户端共享 AES 密钥不能充当硬件身份凭据，单独伪造 UA 不会获得权限。

短票是敏感的临时持有凭据。数据库仅保存票据摘要、用户、过期时间及加密绑定。绑定当前登录令牌、主订阅令牌、UUID、套餐、组、安装记录、配置和池版本。最长 300 秒，首次成功后最多保留 60 秒，原阅后即焚次数或有效期更严格时以原插件为准。下载前后复核授权。撤销会话、禁用账号、流量用尽、过期、变更订阅令牌及更新池后拒绝旧票。关闭时同时拒绝签票和兑换。

Atlas 1.0 在 SubscribeInfo 选择独立链接，2.0 的 XBoardClient 继续委托 V2BoardClient，附加字段只参与进程内候选解析。专属 URL 要求 HTTPS 且匹配所配 API 源。路径经 /sub 标记后加密，不附加原查询参数，不镜像或随跳转发送。网关拒绝缺少插件成功标记的 HTML 等替代响应。两代客户端跳过原订阅正文落盘和快照复用，原有普通订阅缓存策略保持不变。正在运行的代理内核、用户手动保存的配置和历史下载无法远程抹除。

## 回滚及异常处理

1. 关闭 issue，设置 pool_mode=off，在入口阻断专属下载，暂停扩围。按需撤票或替换为空池使修订号改变。紧急情况下先从节点端吊销相关 UUID、轮换地址及凭据，停止现有连接。
2. 在插件管理器停用或卸载。管理器清理短票，保留加密池、影子表和防重放记录。停用后不要把独立数据导入原生节点表。还原旧插件时保持独立入口关闭，核对文件和数据库版本，清理路由、工作进程及主备缓存。管理器限制同版及低版本覆盖，需回退到 1.0.0 时先停用、卸载并移除新插件目录，再安装已校验的历史包。
3. 检查原生短链、普通 API、预览、节点列表、应用模板都无专属地址，旧票不能兑换。再恢复旧客户端配置和网关。若恢复的是历史整库备份，先隔离入口，轮换 HMAC、重置票据与池修订号，复核账号权限后才重新开放。保留加密表不等同于备份，永久清除需另行审批和保留期核对。
4. 出现 403 先检查代理、时钟、会话、灰度和套餐，429 查阅后即焚锁和风控，503 查插件版本、依赖、数据库、重名和 YAML 模板。禁止把错误响应重写成普通节点池下载。

## 隔离验收

以下使用本地合成账号与保留测试域名。复测脚本在 xb-plugins 的 SubscriptionAccess/tests 中。未访问生产。

| 项目 | 结果 |
|---|---|
| 原生管理器和插件包 | 1.0.0 ZIP 上传、安装、启用，升级 1.1.0 默认关闭，灰度签发与下载通过。停用、重启用、卸载、重装、数据库版本和文件版本不一致时验证拒发 |
| Laravel、SQLite、Redis、Go | 原生 Sanctum、网关签名、专属下载、原始 token 不变、普通订阅及备用域名、直连拒绝、错误查询、过期票、单用户撤票、换池、密文损坏和不可信对端检查通过 |
| 运营策略 | 四种分发模式、灰度内外、关闭、观察、正式、UA 冲突、组、套餐、封禁、额度、过期会话及 RiskCenter 限制通过。伪造 XFF 与受信边缘头同时输入，风险审计记录 198.51.100.23 |
| 其他插件 | NodeExt 与 NodeFilter 分别搭配 BurnAfterRead 和 SubscriptionGuard 两种实现，核对本地追加、单次消费、AdaptiveSubscription、SubPreview、RouteNotice 共存和 RiskCenter。独立数据未进入原生短链、API、V1/V2 应用配置、浏览器预览或节点表 |
| 客户端与回归 | 两代客户端实际加密函数产生的 getSubscribe 和下载请求分别经回环网关、Laravel 验证。Flutter 相关测试 76 项通过。Rust 五个库 2001 项通过、6 项忽略。Go 测试、vet 和构建通过。Flutter 调试资源包和 Linux CLI、OpenWrt 调试二进制已构建 |
| 未验证 | 真机 UI、实际 TLS/CDN 多跳和公网出口、真实节点连接及计费、异地数据库复制与高并发、常驻进程热更新、灾备整库回退、所有第三方插件与远端节点源组合。测试不代表上述环境已验收 |
