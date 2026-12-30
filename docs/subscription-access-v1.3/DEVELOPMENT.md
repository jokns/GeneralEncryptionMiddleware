# v1.3 功能开发与维护说明

## 权限边界

每个请求独立建立 Access。初始位为 4（普通）。只有官方短票兑换成功变为 1，V3 原协议 V2 认证成功可变为 2。UA、格式 flag、域名、X-IV、网关成功、登录 Cookie、设备 ID 均不能单独提升身份。普通账号经网关下载普通链接仍按普通身份。加密路径不能证明客户端安装包真实性，V2 证明协议认证，不能证明具体设备平台。连接层、计费、UUID、在线 IP 与设备数保持原逻辑。

V3 的 app/Services 和 SSP 的 src/Services 分别包含 Access.php 与 AccessAdmin.php。跨库约定相同，站点、数据库、缓存、密钥独立。面板特有逻辑在 PanelAccess.php。后续改动先比对这两个同名类，再在两库跑矩阵。禁止通过用户可写参数、User 模型持久字段或进程单例缓存授权结果。

### 请求处理

1. Go 的 main.go 区分 CORS、支付和代理。proxy/proxy.go 解密后确定后端 URI。proxy/trust.go 从网络对端确定来源，清除外来内部头，受保护请求校验方法、路径、目标、头和 4 MiB 正文上限，通过 ReverseProxy.Rewrite 发出。SSP 未列入白名单的请求拒绝，V3 非白名单按未签名普通路径处理。不能为付款、预检或 iOS 合作 API 增加身份。
2. 面板在业务鉴权之前验证传输对端与签名，成功才还原此次来源。V3 的 Http/Middleware/SubscriptionAccess 在 TrustProxies 之前保存 _peer_ip，清除 XFF。SSP 在 public/index.php 创建 Slim 之前保存 ACCESS_PEER_IP 并设置 REMOTE_ADDR，finally 清理。网络出口仅用于既有风控，不新增票据 IP 绑定。
3. 官方取票要求真实登录、本次验签、命中执行范围、单独允许签发及会话有效。下载先识别保留命名空间，再进入原有资格和风控。无效官方票据不进入普通分支。解析凭据可能早于查套餐，计算下发集合时先保留账号、套餐、流量、组、可见性与风控约束，再取身份与 UA 的交集，最后去除模板引用并渲染。拒绝后不可补发全量。
4. 旧规则和新规则分开存储。订阅权限是附加条件。策略与灰度独立，细节见后台手册。正式身份策略缺行拒绝。灰度和正式模式中由已接入的保存钩子创建新资源时写入 0。批量导入、原始 SQL 和后台任务可能绕过模型事件，发布前必须对照清单补齐映射。

### 服务端协议 v1

签名为 HMAC-SHA256，密钥按 64 位十六进制解码为 32 字节。每个字段前置 4 字节大端无符号字节长，摘要用小写十六进制。固定顺序如下。

```text
Version | Id | Kid | Site | Client-IP | Source | Time | Nonce
method | RequestURI | SHA256(body) | SHA256(Authorization) | SHA256(Cookie) | IV | panel
```

前八项及 IV、Signature 使用 X-Gateway- 前缀。版本 1，来源 tcp、cf 或 edge，Nonce 为 16 字节随机数的十六进制，Time 为 Unix 秒，IV 为 16 个允许字符。URI 包括最终后端路径、子目录与原始查询，顺序、转义和空值必须一致。正文按原始字节读取，空字段仍参与摘要。面板用 hash_equals 比较，容差正负 60 秒，Redis NX 保留 nonce 到窗口结束。跨实例共享同站 Redis。Go 测试向量与 SSP test/vector.json 使用公开合成数据，严禁将示例密钥用于站点。

官方票据是 oa1. 加 32 字节随机数的十六进制。Redis 使用 access:{站点}:ticket: 加完整票据的 SHA256，存 uid、session、version、issued 和首次使用时间。首用 HSETNX 后只缩短 TTL。重领不会立即废掉在途票据。用户级撤销递增 version，下载二次核对。Redis 不可用时禁止授权。Redis 应禁用淘汰并监控写入错误，避免版本键先于票据丢失。未启用严格下载的 V3 短票属于有效期内的持有者凭据。

## 按仓库定位

### V3Board

- V1/User/UserController::getSubscribe 经 PanelAccess::issue 复查 USER_SESSIONS 中 auth_data 指纹，在响应内设置同一票据和地址。原凭据不改库。Http/Middleware/Client 在普通长期、OTP、TOTP 前处理官方票与冲突，原订阅、自定义 subscribe_path 以及受限别名 /sub/{accessTicket} 共用控制器。撤销后下载复查用户和会话。
- Protocols/NextinEncrypted::preflight 复用原有五个头、完整 URI 和原证明逻辑。仅在执行流程预检，渲染复用请求级结果，沿用原重试规则。官方与 V2 同时声明拒绝。V2 不套官方订阅加密。旧 V1 或仅 UA 命中只选择格式。
- ServerService 的用户列表使用 PanelAccess::filter。ClientController 先拿原始可见列表，应用 InsiderGuard 诱饵，过滤，再由 Subscriptions/SourceService::append 在读取源条目前检查资格和 UA，带来源 ID 合并后复查。受限用户不追加真实源。后台刷新快照与用户下发是不同操作。禁止把按源缓存的快照直接作为用户响应。官方权限不会因调用用户节点 API 自动继承。
- 活跃身份的 Clash 系列输出由 PanelAccess::clash 清理静态代理、提供者与失效成员。profiles 按身份位选模板、dns、rules、rewrite、exclude。AppController 与各格式仍需各自审查。用户列表安装策略后使用 private, no-store 避免跨身份 304。新渲染器要测最终字节、策略组、别名及空集。
- 原管理前端构建引用 jokns/v2board-admin，未改外库和打包文件。resources/access.html 独立调用 V1/Admin/AccessController，保留原配置 API。

### SSPanel-Metron-Next

- 保留 AuthController、二步验证、无 Origin 的原生设备协商、atlas_device_v1 和传统 Cookie。DeviceSession::authorized 按稳定设备 ID、归属、refresh_until、账号及原绑定复查。续期传 id、refresh、next，保留既有轮换恢复，下载不携带刷新材料。原站已启用登录 IP 绑定时原策略仍适用。
- VueController::getUserInfo 在原登录成功后取票，getSubinfo 和 getSSD 共用本请求票据，ssrSubToken、subInfo、url_subinfo 保留原结构及一次编码。LinkController::GetContent 对官方链接强制本次验签，再复核会话与用户。普通链接继续原临时链接及清理。Auth::logout 处理设备撤销或传统指纹撤销。Redis 驱动直接在外部删 SID 的即时同步仍须验证。
- Utils/URL::filterSubscriptionNodes、MU、Node::visibleInUserList 及 Metron 的相关路径复用策略。节点按 ssp{sort}:{id} 编号，改变 sort 后要复核新键。合作 /api/v1/app/* 保留原入口，不能授予 NEXTIN。共享 /link 或节点查询需检查现网合作用户差异。
- 观察模式禁止写入策略。SSP 管理页通过 /admin 路由组、管理员权限、同源 Origin 和自定义头校验。SSP 不提供 NEXTIN 配置。

### Atlas 两代

- 1.0 从 lib/models/config/metron_gateway.dart 到 SSPanelMetronBaseApi、AuthApi、SubscriptionService。按 issuer 选择受信网关，每次构造路径和 IV。AppConfigService 在已启用配置切换时清订阅缓存。当前 SSP 重置路由为小写 GET /getnewsubtoken，新模式按该路由发送一次，旧模式保持历史 POST，勿用重置代替临时换票。
- 2.0 的 proxy-panel/models.rs、client.rs、sspanel.rs 处理配置和请求。proxy-ffi 的 panel_client、device_session、node_fetch、subscription_encryption 负责注入、续期、候选和传输。开启 SSP 网关后由适配器控制读取重试，外围容灾不再重放整个操作。配置变化清理旧链接、快照、用户短缓存和订阅文件。内部候选的 metron-iv 片段在下载层消费，禁止写入请求 URI、日志或持久化地址。app-manager/web 包含编辑器修改。
- 原版模式仍按原策略处理域名、代理与独立订阅。网关启用后账号 issuer 和传输地址分开，主下载限预授权入口，不向自定义源投递官方票据。独立第三方源、客户端分流、DNS、覆盖脚本及本地节点不受面板完整控制。切换不能收回已下载文件或关闭现有连接。
- 只有原设备协议确认 device_denied 才按撤销处理。票据失效由临时订阅调度重新取链接。登录、重置、购买、轮换不能因网络错误自动重放。离线退出不代表远端已确认撤销。

### XBoard 独立插件

只读核对 Xboard-master master d826a3b32f73bde24acce2a3ab033c6538ce121d。SubscriptionAccess 插件在 client.subscribe.servers 优先级 10000 观察普通候选。NodeExt 在前。RouteNotice 可预组装列表绕过，用户 ServerController 可直读 ServerService，核心先消费 token，早期 TrustProxies 和限流不能由此钩子修正。按任务书 4.5 限为观察。未改核心、vendor 或其他插件。若将来核心提供统一签票前、消费前、最终列表和停用隔离能力，应先补齐所有出口与停用测试，再讨论授权。XB 客户端仍沿用旧链路，2.0 的 xboard.rs 委托 V2BoardClient。

## 维护检查单

新增协议或外部源要同时注册资源键、管理清单、初始权限、节点列表、主备订阅、渲染模板和审计。变更路径要对照两代客户端、Go 允许表和面板路由。修改票据或签名字段需增加版本并保留在途窗口。排查故障按请求 ID 查询脱敏事件，不能记录完整 URL、查询、密钥、Cookie、认证证明或节点凭据。新增测试至少含未配置、旧 UA、伪造 UA、双重拒绝、关闭回退、重复兑换和独立撤销。

## 本次复查补充

启用面板保护后，受保护 GET 不向上游发送旧 If-None-Match 或 If-Modified-Since。受保护响应统一 private, no-store，移除 ETag 和 Last-Modified。若上游仍返回 304，网关按上游错误返回 502，客户端不得重用旧身份缓存。未启用保护时维持原行为。受信边缘返回的映射 IPv4 先归一化再判断未指定地址及组播。使用 go test -count=1 ./...、go vet ./... 和独立 Redis 的 tests/contract.sh 复测。启用前清空旧 CDN、镜像和设备缓存，已有离线快照不能由此远程收回。
