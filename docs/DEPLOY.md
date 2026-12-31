# 部署可信回源网关（v1.3）

适用于本库 [PR #1](https://github.com/jokns/GeneralEncryptionMiddleware/pull/1) 合并版本 `2aeac03`。以下以 Debian 12、宝塔 Nginx、SSPanel-Metron-Next 和支持 SSP 中间件的 1.0 / 2.0 客户端为例。先部署到隔离测试站。合并网关代码不会自动更新面板、插件或客户端。

## 1. 选对模式

每个站点、每种面板单独运行一个进程。不同实例使用独立目录、端口、站点标识和密钥。已有服务保留原入口，新开测试域名。

| ACCESS_PANEL | 解密后路径及处理 | 配套要求 |
|---|---|---|
| 空值 | 普通路径拼 API_PREFIX，带 /sub/ 的订阅去掉 /sub，不签名 | 旧客户端维持原配置 |
| ssp | 直接拼入后端根地址，跳过 API_PREFIX 和订阅标记处理，拒绝 /api/* | 支持可信回源的 Metron 和 SSP 客户端 |
| v3 | 默认 /api/v1，已有完整前缀时不重复拼接，/sub/ 标记用于完整订阅路径 | 配套 V3Board 验签及票据功能 |
| xb | 只为 GET /api/v1/user/getSubscribe 和独立池下载签名 | 配套 XBoard 插件，见第 7 节 |

只用表中小写值。拼错可能进入未签名流程。SSP 登录用 `POST /auth/login`，续期用 `POST /auth/device/refresh`，用户信息用 `GET /getuserinfo`，下载用 `GET /link/{token}`。若客户端发的是 `/api/v1/app/applogin`，改前缀无法接入 SSP 专用模式。网关不转换接口或返回格式。支付回调不参与签名，建议继续用原站入口。

## 2. 准备域名、面板和密钥

示例链路为客户端 → https://gateway.example.com/gw/密文 → 同机 Nginx → 127.0.0.1:18354 → https://origin.example.com/root 。逻辑面板地址为 https://panel.example.com/root 。部署时替换全部示例域名。站点装在根目录时去掉 /root。回源域名不能指回网关。

1. 给入口签发有效证书，先用 DNS 直连测试。独立回源只允许网关出口访问，跨机用 HTTPS，原站保留原始 URI、查询、Authorization、Cookie、多个 Set-Cookie 和网络对端。公开入口丢弃外来 X-Gateway-* 与伪造转发头。两端校时，检查 `timedatectl status`。
2. 备份面板数据库、配置、旧客户端配置和 Nginx 站点。按[面板安装与迁移](subscription-access-v1.3/OPERATIONS.md)核对配套版本、设备表和迁移记录。仅在确认尚未迁移的配套 SSP 测试库执行以下命令（在面板目录，用已配置的 MySQL 登录项和真实库名）。

```bash
composer install --no-interaction --prefer-dist
mysql --login-path=ssp_test ssp_test -e "SHOW TABLES LIKE 'atlas_devices'"
mysql --login-path=ssp_test ssp_test < sql/subscription_access.sql
```

3. 在安全终端分别执行 `openssl rand -hex 8` 生成 16 个 ASCII 字符的 AES_KEY，`openssl rand -hex 32` 生成 64 位十六进制 ACCESS_SECRET。已有客户端沿用其匹配的路径密钥。后者仅放在网关与面板，绝不下发客户端。不要把真密钥放在 Git、截图或工单。
4. 将 [SSP 配置片段](subscription-access-v1.3/examples/ssp.php.example)合入面板 `config/.config.php`，不要重复 PHP 起始标签。site 填 metron-test，keys 下 edge01 → k01 填 ACCESS_SECRET，peers 填面板实际看到的网关传输对端 IP（跨机不要照抄 127.0.0.1）。先保持 mode=off、issue=false、strict=true，users 改成测试用户整数 ID。检查 baseUrl、authDriver 和数组加载，重载对应 PHP-FPM，确认旧登录和普通订阅正常。

## 3. 编译和安装

用已获本库读取权限的账号，在安装了 Go 1.24 或兼容新版、Git、CA 证书的 Linux 构建机执行。下例安装部分需要 root。宝塔已装 Nginx 时无需另装系统 Nginx。私库使用已授权 SSH 密钥，首次连接先核实主机指纹。

```bash
set -eu
git clone git@github.com:jokns/GeneralEncryptionMiddleware.git gem-src
cd gem-src
git checkout --detach 2aeac035420df58c7701ff25d403aa6a94d78e5a
go version
go mod verify
go test -count=1 ./...
go vet ./...
CGO_ENABLED=0 go build -trimpath -o gateway .
id -u gemssp >/dev/null 2>&1 || useradd --system --no-create-home --shell /usr/sbin/nologin gemssp
install -d -o root -g gemssp -m 0750 /opt/gem-ssp
install -o root -g gemssp -m 0750 gateway /opt/gem-ssp/gateway
cd /opt/gem-ssp
test -e .env || install -o root -g gemssp -m 0640 /dev/null .env
```

以上为本机架构构建。异机构建需匹配目标 GOARCH（amd64 或 arm64）。不要在含生产密钥的目录运行 build.sh，它会复制 .env 到 dist/.env.example。

## 4. 配置 SSP、V3Board、XBoard 和网站主题实例

只部署一种面板时，复制对应的一整段到该实例的 `.env`。第 2 节的 SSP 数据库和 PHP 操作仅用于 SSP。V3Board 和 XBoard 请按下方各自的面板步骤准备。三站并行时，从第 3 节安装命令开始，按表替换目录、系统用户、服务名和端口。第 5、6、8、9 节中的命令也要同步替换。

| 面板 | 配置文件 | 系统用户 / 服务 | Nginx 上游 | 客户端网关源 |
|---|---|---|---|---|
| SSP | /opt/gem-ssp/.env | gemssp / gem-ssp | 127.0.0.1:18354 | https://gateway.example.com |
| V3Board | /opt/gem-v3/.env | gemv3 / gem-v3 | 127.0.0.1:18355 | https://v3-gw.example.com |
| XBoard | /opt/gem-xb/.env | gemxb / gem-xb | 127.0.0.1:18356 | https://xb-gw.example.com |

示例均为同机 Nginx 转发到 Go。替换示例域名及两个密钥占位符，每站分别生成密钥。客户端只持有 AES_KEY。网关读取工作目录下的 .env，进程环境变量优先。修改后重启对应服务，面板准备好后再切换客户端。

### 4.1 SSPanel-Metron-Next

`/opt/gem-ssp/.env`

```dotenv
# Nginx 与网关同机，仅监听 IPv4 回环
LISTEN_HOST=127.0.0.1
# 本实例监听端口，与 Nginx proxy_pass 一致
PORT=18354
# 面板回源根地址，保留实际子目录，末尾不加斜杠，不含 API 前缀
BACKEND_API_URL=https://origin.example.com/root
# 公网入口路径，须与客户端及 Nginx location 匹配
PATH_PREFIX=/gw
# SSP 跳过 API 前缀，保持空值
API_PREFIX=
# SSP 不处理此标记，下载直接使用 /link/{token}
SUBSCRIPTION_PREFIX=/sub
# 客户端路径密钥，16 个可打印 ASCII 字符，已有客户端须保持一致
AES_KEY=REPLACE_16_ASCII
# SSP 专用签名模式，拒绝 /api/*
ACCESS_PANEL=ssp
# 站点唯一 ID，须与面板一致，上线后保持固定
ACCESS_SITE=metron-test
# 网关 ID，对应面板 keys 的第一层键
ACCESS_GATEWAY=edge01
# 密钥版本 ID，对应 keys 的第二层键，轮换时更换
ACCESS_KID=k01
# 服务端签名密钥，openssl rand -hex 32 生成，填入面板对应键值
ACCESS_SECRET=REPLACE_WITH_64_HEX_DIGITS
# 仅信任直接上游 Nginx，由它覆盖 X-Edge-IP，多段用英文逗号分隔
ACCESS_PROXY_CIDRS=127.0.0.1/32
# 仅 Cloudflare 直接连接 Go 时填写可信网段，经过 Nginx 时留空
ACCESS_CF_CIDRS=
# 额外静态路由，默认留空，面板同步支持后可填 GET /custom-sub
ACCESS_ROUTES=
# 填浏览器来源以启用下方白名单，星号会放行全部来源
CORS_ORIGIN=https://panel.example.com
# 实际允许的 Origin，含协议，不含路径，多项用英文逗号分隔
ALLOWED_ORIGINS=https://panel.example.com
# 加密请求回源超时，单位毫秒，30000 为 30 秒
REQUEST_TIMEOUT=30000
# 请求日志开关，生产关闭以免记录敏感路径
ENABLE_LOGGING=false
# 调试模式，生产关闭
DEBUG_MODE=false
# 免加密支付回调的精确路径，多个用英文逗号分隔，走原站时留空
ALLOWED_PAYMENT_NOTIFY_PATHS=
```

面板使用第 2 节的配置，客户端见第 7 节。登录解密后应为 POST /auth/login，原站位于 /root 时最终回源 /root/auth/login。

### 4.2 V3Board（V3B）

`/opt/gem-v3/.env`

```dotenv
# Nginx 与网关同机，仅监听 IPv4 回环
LISTEN_HOST=127.0.0.1
# 本实例监听端口，与 Nginx proxy_pass 一致
PORT=18355
# 面板回源根地址，保留实际子目录，末尾不加斜杠，不含 API 前缀
BACKEND_API_URL=https://v3-origin.example.com
# 公网入口路径，须与客户端及 Nginx location 匹配
PATH_PREFIX=/gw
# 普通 API 前缀，完整路径已含该前缀时不会重复拼接
API_PREFIX=/api/v1
# 完整订阅路径的标记，与客户端一致，转发时去掉 /sub
SUBSCRIPTION_PREFIX=/sub
# 客户端路径密钥，16 个可打印 ASCII 字符，已有客户端须保持一致
AES_KEY=REPLACE_16_ASCII
# V3Board 签名模式，值为 v3，不能写 v3b
ACCESS_PANEL=v3
# 站点唯一 ID，须与面板一致，上线后保持固定
ACCESS_SITE=v3-test
# 网关 ID，对应面板 keys 的第一层键
ACCESS_GATEWAY=edge01
# 密钥版本 ID，对应 keys 的第二层键，轮换时更换
ACCESS_KID=k01
# 服务端签名密钥，openssl rand -hex 32 生成，填入面板对应键值
ACCESS_SECRET=REPLACE_WITH_64_HEX_DIGITS
# 仅信任直接上游 Nginx，由它覆盖 X-Edge-IP，多段用英文逗号分隔
ACCESS_PROXY_CIDRS=127.0.0.1/32
# 仅 Cloudflare 直接连接 Go 时填写可信网段，经过 Nginx 时留空
ACCESS_CF_CIDRS=
# 额外静态路由，默认留空，面板同步支持后可填 GET /custom-sub
ACCESS_ROUTES=
# 填浏览器来源以启用下方白名单，星号会放行全部来源
CORS_ORIGIN=https://v3-panel.example.com
# 实际允许的 Origin，含协议，不含路径，多项用英文逗号分隔
ALLOWED_ORIGINS=https://v3-panel.example.com
# 加密请求回源超时，单位毫秒，30000 为 30 秒
REQUEST_TIMEOUT=30000
# 请求日志开关，生产关闭以免记录敏感路径
ENABLE_LOGGING=false
# 调试模式，生产关闭
DEBUG_MODE=false
# 免加密支付回调的精确路径，多个用英文逗号分隔，走原站时留空
ALLOWED_PAYMENT_NOTIFY_PATHS=
```

**V3Board 面板端** 先备份并按[安装步骤](subscription-access-v1.3/OPERATIONS.md)导入 database/subscription_access.sql，再将[面板参数](subscription-access-v1.3/examples/v3.env.example)合入 V3Board 自己的 .env。不要把网关整段复制到面板。

- ACCESS_SITE 同为 v3-test。ACCESS_PEERS 填面板实际看到的网关传输对端 IP，不能直接照搬网关的 ACCESS_PROXY_CIDRS。
- 面板填 `ACCESS_KEYS='{"edge01":{"k01":"REPLACE_WITH_64_HEX_DIGITS"}}'`，将占位符换成本网关 ACCESS_SECRET。改过网关 ID 或 kid 时同时改键名。
- 首次保持 ACCESS_MODE=off、ACCESS_ISSUE=false、ACCESS_STRICT=false、ACCESS_ENCRYPT=false。保留已有 V2 响应加密配置。在面板目录运行 `php artisan config:clear` 和 `php artisan route:clear`，重载常驻进程。
- 客户端网关源填 https://v3-gw.example.com ，路径 /gw，密钥填本站 AES_KEY。验证 GET /user/getSubscribe 回源 /api/v1/user/getSubscribe，GET /sub/api/v1/client/subscribe 回源 /api/v1/client/subscribe。

### 4.3 XBoard（XB）

`/opt/gem-xb/.env`

```dotenv
# Nginx 与网关同机，仅监听 IPv4 回环
LISTEN_HOST=127.0.0.1
# 本实例监听端口，与 Nginx proxy_pass 一致
PORT=18356
# 面板回源根地址，保留实际子目录，末尾不加斜杠，不含 API 前缀
BACKEND_API_URL=https://xb-origin.example.com
# 公网入口路径，须与客户端及 Nginx location 匹配
PATH_PREFIX=/gw
# 普通 API 前缀，完整路径已含该前缀时不会重复拼接
API_PREFIX=/api/v1
# 两代客户端独立池下载固定用 /sub，转发时去掉该标记
SUBSCRIPTION_PREFIX=/sub
# 客户端路径密钥，16 个可打印 ASCII 字符，已有客户端须保持一致
AES_KEY=REPLACE_16_ASCII
# XBoard 插件模式，仅签名 getSubscribe 和独立池下载
ACCESS_PANEL=xb
# 站点唯一 ID，须与面板一致，上线后保持固定
ACCESS_SITE=xb-demo
# 网关 ID，对应面板 keys 的第一层键
ACCESS_GATEWAY=edge01
# 密钥版本 ID，对应 keys 的第二层键，轮换时更换
ACCESS_KID=k01
# 服务端签名密钥，openssl rand -hex 32 生成，填入面板对应键值
ACCESS_SECRET=REPLACE_WITH_64_HEX_DIGITS
# 仅信任直接上游 Nginx，由它覆盖 X-Edge-IP，多段用英文逗号分隔
ACCESS_PROXY_CIDRS=127.0.0.1/32
# 仅 Cloudflare 直接连接 Go 时填写可信网段，经过 Nginx 时留空
ACCESS_CF_CIDRS=
# XB 使用固定签名范围，此项留空，不能扩展 XB 签名路由
ACCESS_ROUTES=
# 填浏览器来源以启用下方白名单，星号会放行全部来源
CORS_ORIGIN=https://xb-panel.example.com
# 实际允许的 Origin，含协议，不含路径，多项用英文逗号分隔
ALLOWED_ORIGINS=https://xb-panel.example.com
# 加密请求回源超时，单位毫秒，30000 为 30 秒
REQUEST_TIMEOUT=30000
# 请求日志开关，生产关闭以免记录敏感路径
ENABLE_LOGGING=false
# 调试模式，生产关闭
DEBUG_MODE=false
# 免加密支付回调的精确路径，多个用英文逗号分隔，走原站时留空
ALLOWED_PAYMENT_NOTIFY_PATHS=
```

**XBoard 面板端** 先按[插件手册](subscription-access-v1.3/XBOARD.md)安装或升级 SubscriptionAccess 1.1.0。后台按[插件示例](subscription-access-v1.3/examples/xb-plugin.json)设置 site 为 xb-demo、pool_mode 为 off、issue 为 false。

- 每台面板在非公开路径 `storage/app/xb-access.json` 写入[信任配置](subscription-access-v1.3/examples/xb-access.json)。origin 填 https://xb-gw.example.com ，不带 /gw 或尾斜杠。site 与后台一致，peers 填面板实际看到的网关对端 IP，keys.edge01.k01 填 XB 网关 ACCESS_SECRET。仅允许运行账号读取。
- [客户端 apiSettings](subscription-access-v1.3/examples/xb-client.json) 的 urls 指向上述 origin，key 填 XB 的 AES_KEY，path 填 /gw，subscriptionPrefix 填 /sub。
- GET /api/v1/user/getSubscribe 和独立池下载必须保留单个非空 User-Agent。下载解密路径为 /sub/xb-access/oa1. 加 64 位小写十六进制票据，不带查询参数。普通登录成功不能证明独立池验签通过。

### 4.4 网站主题独立部署（传统加密模式）

适用于 wmsxwd-theme 和启用加密路径的 xbnext-theme。只部署主题时，从第 3 节完成编译后直接执行本节，无需为主题导入订阅表或启用签票。已有客户端网关继续运行，勿清空其 ACCESS_PANEL。每个后端站点单独部署一份，第二站另选用户、目录、端口、域名和密钥。

| 用途 | 示例 | 填写位置 |
|---|---|---|
| 用户浏览器打开的主题 | https://www.example.com | 两项 CORS 配置 |
| 主题请求的独立入口 | https://theme-api.example.com | 主题 urls、Nginx HTTPS 站点 |
| 真实面板 | https://origin.example.com | BACKEND_API_URL，避免回指入口 |
| 本机进程 | 127.0.0.1:18357 | PORT、Nginx 上游 |

#### ① 安装主题实例

在第 3 节编译出 gateway 的目录以 root 执行。已有二进制时按第 9 节更新，保留原配置。

```bash
set -eu
id -u gemtheme >/dev/null 2>&1 || useradd --system --no-create-home --shell /usr/sbin/nologin gemtheme
install -d -o root -g gemtheme -m 0750 /opt/gem-theme
test -e /opt/gem-theme/gateway || install -o root -g gemtheme -m 0750 gateway /opt/gem-theme/gateway
test -e /opt/gem-theme/.env || install -o root -g gemtheme -m 0640 /dev/null /opt/gem-theme/.env
```

编辑 `/opt/gem-theme/.env`，替换域名和 AES_KEY。检查启动环境中没有继承其他服务的 ACCESS_PANEL 或密钥，已有环境变量会覆盖文件值。

```dotenv
# Nginx 与网关同机，仅监听 IPv4 回环
LISTEN_HOST=127.0.0.1
# 本实例监听端口，与 Nginx proxy_pass 一致
PORT=18357
# 面板回源根地址，保留实际子目录，末尾不加斜杠，不含 API 前缀
BACKEND_API_URL=https://origin.example.com
# 公网入口路径，对应主题 middleware.path 和 Nginx 入口
PATH_PREFIX=/api
# 传统模式会拼此前缀，主题加密前只传 /user/info 等相对路径
API_PREFIX=/api/v1
# 完整订阅路径的标记，按主题约定配置，转发时去掉 /sub
SUBSCRIPTION_PREFIX=/sub
# 必填，与主题实际加密密钥一致，不能用签名密钥或照抄占位符
AES_KEY=REPLACE_16_ASCII
# 必须留空，启用传统加密转发，不启用面板签名
ACCESS_PANEL=
# 不绑定可信签名站点
ACCESS_SITE=
# 不声明可信网关身份
ACCESS_GATEWAY=
# 不选择签名密钥版本
ACCESS_KID=
# 不配置服务端签名密钥，禁止复制客户端网关的值
ACCESS_SECRET=
# 仅信任直接上游 Nginx，由它覆盖 X-Edge-IP，多段用英文逗号分隔
ACCESS_PROXY_CIDRS=127.0.0.1/32
# 仅 Cloudflare 直接连接 Go 时填写可信网段，经过 Nginx 时留空
ACCESS_CF_CIDRS=
# 传统转发不使用签名路由白名单，留空
ACCESS_ROUTES=
# 填浏览器来源以启用下方白名单，星号会放行全部来源
CORS_ORIGIN=https://www.example.com
# 实际允许的 Origin，含协议，不含路径，多项用英文逗号分隔
ALLOWED_ORIGINS=https://www.example.com
# 加密请求回源超时，单位毫秒，30000 为 30 秒
REQUEST_TIMEOUT=30000
# 请求日志开关，生产关闭以免记录敏感路径
ENABLE_LOGGING=false
# 调试模式，生产关闭
DEBUG_MODE=false
# 免加密支付回调的精确路径，多个用英文逗号分隔，走原站时留空
ALLOWED_PAYMENT_NOTIFY_PATHS=
```

#### ② 启动与反向代理

- **aaPanel Supervisor**：按 5.1 添加一条记录，名称 `gem-theme`，用户 `gemtheme`，运行目录 `/opt/gem-theme`，启动命令 `/opt/gem-theme/gateway`，进程数 1。权限检查脚本用 `panel=theme`。
- **systemd**：也可复制 5.2 的模板，将文件名、目录和命令中的 gem-ssp 全部改为 gem-theme，gemssp 改为 gemtheme，描述改为 Theme。仅启用一种守护方式。
- **Nginx**：为 theme-api.example.com 单独建 HTTPS 站点，将以下配置放入其 server 块。保留证书验证路径，按第 6 节检查并重载。不要把此规则加到面板原生 /api/ 入口。使用 CDN 时先按第 6 节还原真实 IP。

```nginx
location ^~ /api/ {
    access_log off;
    proxy_pass http://127.0.0.1:18357;
    proxy_http_version 1.1;
    proxy_set_header Host $host;
    proxy_set_header Connection "";
    proxy_set_header X-Edge-IP $remote_addr;
    proxy_set_header Forwarded "";
    proxy_set_header X-Forwarded-For "";
    proxy_set_header X-Real-IP "";
    proxy_set_header CF-Connecting-IP "";
    proxy_next_upstream off;
    proxy_cache off;
    proxy_redirect off;
}
```

保留 Origin、X-IV、Authorization 和 OPTIONS。不要重复加 CORS 响应头。传统模式不提供可信签名，面板仍须执行用户鉴权，勿将主题出口授予客户端专属权限。

#### ③ 修改主题配置

先备份原文件。只合并对应字段，保留其他配置。urls 仅填 HTTPS 来源，路径单独填。前端参数公开可见。

- **wmsxwd-theme**：在 middleware.json 设置 middleware.enabled 为 true、middleware.urls 为 `["https://theme-api.example.com"]`、middleware.path 为 `/api`。AES_KEY 沿用主题构建时的值。新增未授权域名时，在**主题站点提供 middleware.json 的响应**中加入下方授权头，已有授权来源用空格追加保留。检查 CDN 未剥离该头。
- **xbnext-theme**：在 theme.json 的 middleware 中设置相同的 enabled、urls 和 path，并将 key 设为与本实例 AES_KEY 一致的 16 位十六进制字符串。空 key 会走明文路径，无法通过此入口。不要把服务端 ACCESS_SECRET 写入任一主题。

```nginx
# 仅用于 wmsxwd-theme 的 middleware.json 响应
add_header X-Theme-Origins "https://theme-api.example.com" always;
```

#### ④ 验收与撤回

```bash
curl -i http://127.0.0.1:18357/api/probe
curl -i -X OPTIONS https://theme-api.example.com/api/probe \
  -H 'Origin: https://www.example.com' \
  -H 'Access-Control-Request-Method: POST' \
  -H 'Access-Control-Request-Headers: authorization,content-type,x-iv'
```

第一条应报 400 缺少 X-IV。第二条应返回成功状态、匹配主题的 Access-Control-Allow-Origin 和允许的请求头。用浏览器网络面板确认实际请求走新入口，逐项测试游客配置、登录、用户信息、套餐、测试订单、工单和普通订阅，复查原客户端仍可用。400 先查密钥和 X-IV，403 查来源及面板权限，404 查路径重复和签名模式，502 查进程与回源。

异常时还原主题 JSON 和原授权头，刷新 CDN 及浏览器缓存，确认流量切回旧入口后仅停止 gem-theme。订单状态不明时先查单，避免重复提交。

## 5. 启动网关（两种方式选一种）

同一实例只能由一个管理器启动。使用 aaPanel 的用户按 5.1 操作后直接进入第 6 节。使用系统服务的用户跳到 5.2。

### 5.1 aaPanel / 宝塔 Supervisor

#### 第一步：安装插件并检查文件

在 aaPanel 的 App Store（软件商店）搜索 Supervisor，安装后打开 Settings（设置），确认 Supervisor 服务正在运行，并检查其开机启动设置。已有插件时沿用现有服务。不同版本的菜单名称可能略有差异。

完成第 3 节安装和第 4 节配置后，在面板终端以 root 执行以下检查。只需修改第一行，SSP 选 `ssp`，V3Board 选 `v3`，XBoard 选 `xb`。

```bash
panel=ssp
dir="/opt/gem-$panel"
account="gem$panel"
id "$account" && runuser -u "$account" -- sh -c '
  cd "$1" && test -x ./gateway && test -r ./.env && test -s ./.env
' sh "$dir" && echo "目录、程序和配置权限检查通过"
```

未显示通过时先检查第 3 节的用户、目录和权限。程序名应为 gateway，配置文件名为 .env（文件管理器中需显示隐藏文件）。不要把工作目录放在公开网站根目录下。

**从 systemd 切换时**，先确认原服务名并安排短暂停机。仅对已经由 systemd 管理的目标实例执行以下命令。全新安装跳过此步。

```bash
# 沿用上面的 panel 变量，同一终端执行
systemctl disable --now "gem-$panel.service"
ss -lntp | grep -E ':(18354|18355|18356)\b' || true
```

确认目标端口已释放。其他实例可以继续运行。保留原 unit 文件便于回退。

#### 第二步：添加守护进程

打开 Supervisor → Add Daemon（添加守护进程），按所选面板**纵向复制一列**。三站并行时添加三条记录。若用户下拉列表没有对应账号，先确认系统账号已创建并刷新插件。仍无法选择时按 5.2 运行，避免以 root 启动网关。

| 表单字段 | SSP | V3Board | XBoard |
|---|---|---|---|
| 名称 Name | `gem-ssp` | `gem-v3` | `gem-xb` |
| 启动用户 User | `gemssp` | `gemv3` | `gemxb` |
| 运行目录 Run directory | `/opt/gem-ssp` | `/opt/gem-v3` | `/opt/gem-xb` |
| 启动命令 Start command | `/opt/gem-ssp/gateway` | `/opt/gem-v3/gateway` | `/opt/gem-xb/gateway` |
| 进程数量 Processes | 1 | 1 | 1 |
| 备注（可选） | SSP 18354 | V3B 18355 | XB 18356 |

**运行目录必须是 .env 所在目录**。启动命令只填程序绝对路径，不加 nohup、&、sudo 或密钥。环境变量栏留空，避免覆盖 .env。进程数量固定为 1，多个进程会争用同一端口。

若插件提供高级设置，按下表填写。只有基础表单时，保存后通过任务配置核对对应项，避免重复添加同名任务。

| Supervisor 参数 | 建议值 | 用途 |
|---|---|---|
| autostart | true | Supervisor 启动时拉起该任务 |
| autorestart | true | 进入运行状态后意外退出时重新拉起，手动停止仍有效 |
| startsecs | 5 | 持续运行 5 秒后判定启动成功 |
| startretries | 3 | 启动阶段连续失败时的重试次数 |

#### 第三步：启动与验证

保存后查看该任务。若为 STOPPED，点击启动。等待超过 5 秒，刷新确认状态为 RUNNING。在终端按所选实例修改端口。

```bash
# SSP 18354，V3Board 18355，XBoard 18356
port=18354
ss -lntp "sport = :$port"
curl -i --max-time 5 "http://127.0.0.1:$port/gw/probe"
```

预期仅监听 127.0.0.1，探测返回 HTTP 400 并提示缺少 X-IV。说明入口收到请求，仍需按第 6 至 8 节验证 HTTPS、登录和订阅。下次服务器重启后复查 Supervisor 服务、任务状态和端口，确认开机自启生效。

#### 第四步：日志、更新与回退

- **BACKOFF / FATAL**：打开该任务的错误日志。找不到 .env 时检查运行目录和文件读取权限，permission denied 时核对用户和可执行权限，address already in use 时检查旧服务及进程数量。修正后手动启动任务。
- **改配置或更新程序**：按第 9 节备份和替换文件，再在 Supervisor 列表中重启对应的单条任务，复查端口及探测结果。不要重启整个 Supervisor，以免打断其他业务。
- **退回原 systemd 服务**：先停止该任务并关闭其自动启动，或备份任务设置后移除这一条守护记录。确认端口释放，原 unit 仍在且指向正确目录后，执行 `systemctl enable --now gem-ssp.service`（按实例替换服务名）。重新探测，确认没有双重启动。

参考 [Supervisor 进程配置参数](https://supervisord.org/configuration.html#program-x-section-settings)。

### 5.2 systemd 守护

创建 `/etc/systemd/system/gem-ssp.service`。

```ini
[Unit]
Description=General Encryption Middleware for SSP
After=network-online.target
Wants=network-online.target

[Service]
Type=simple
User=gemssp
Group=gemssp
WorkingDirectory=/opt/gem-ssp
ExecStart=/opt/gem-ssp/gateway
Restart=on-failure
RestartSec=5
NoNewPrivileges=true
PrivateTmp=true
ProtectSystem=strict
ProtectHome=true

[Install]
WantedBy=multi-user.target
```

```bash
systemctl daemon-reload
systemctl enable --now gem-ssp
systemctl status gem-ssp --no-pager
ss -lntp | grep ':18354'
curl -i http://127.0.0.1:18354/gw/probe
```

应仅监听 127.0.0.1，探测返回 400 缺少 X-IV。这只证明进程接到请求。若启动失败，检查 `journalctl -u gem-ssp -n 50 --no-pager` 和 .env 读取权限。

## 6. 宝塔 / Nginx 与真实 IP

宝塔 → 网站 → 新建独立入口站 → SSL 配置证书 → 配置文件。在 HTTPS server 内加入以下内容。已有同名 location 时先合并，避免重复。不要启用 PHP、缓存或重写密文路径。proxy_pass 端口后不能加斜杠，否则 /gw/ 会被替换。

```nginx
# In an isolated HTTPS server block. Go trusts this proxy only.
location ^~ /gw/ {
    access_log off;
    proxy_http_version 1.1;
    proxy_pass http://127.0.0.1:18354;
    proxy_set_header Host $host;
    proxy_set_header Connection "";
    proxy_set_header X-Edge-IP $remote_addr;
    proxy_set_header Forwarded "";
    proxy_set_header X-Forwarded-For "";
    proxy_set_header X-Real-IP "";
    proxy_set_header CF-Connecting-IP "";
    proxy_next_upstream off;
    proxy_cache off;
    proxy_redirect off;
}
location / {
    return 404;
}
```

保留证书续签所需的验证路径。宝塔使用 `/www/server/nginx/sbin/nginx -t` 检查后在面板重载。系统版运行 `nginx -t && systemctl reload nginx`。关闭 CDN 缓存和重试，检查错误日志、APM 和源站日志不会保留完整 URI、令牌、请求或响应正文。

| 网络结构 | IP 配置 |
|---|---|
| 用户 → Nginx → Go | 使用上例。Nginx 覆盖 X-Edge-IP，Go 只信任回环上一跳 |
| Cloudflare → Nginx → Go | Nginx 只信任经核实的 Cloudflare 出口段，逐项 set_real_ip_from，使用 real_ip_header CF-Connecting-IP，限制源站访问并校验本域来源，拒绝缺失、重复或非法头。Go 仍只信任 Nginx |
| Cloudflare 直接连接 Go | 仅限已有独立安全传输和来源隔离的部署。用 ACCESS_CF_CIDRS 指定直接上游，勿与 ACCESS_PROXY_CIDRS 重叠。本教程的回环监听不适用 |

两组留空时 Go 取 TCP 对端，同机反代会看到回环地址。禁止信任全网。面板保留传输对端供 peers 校验，验签后核对业务 IP，避免重复还原。使用两条不同出口网络的测试设备，比对入口、面板登录及限流记录，并确认客户端自带的转发头不能改变结果。

## 7. 客户端与其他面板

**SSP** 在两代支持该功能的客户端分别合并 [开启示例](subscription-access-v1.3/examples/ssp-on.json)中的 `sspanelMetronConfig.middleware`。保留原 subscription.sources 和所有其他字段。单入口可按以下配置。

```json
{
  "sspanelMetronConfig": {
    "middleware": {
      "enabled": true,
      "issuerUrls": ["https://panel.example.com/root"],
      "gatewayUrls": ["https://gateway.example.com"],
      "subscriptionGatewayUrls": ["https://gateway.example.com"],
      "key": "REPLACE_16_ASCII",
      "pathPrefix": "/gw"
    }
  }
}
```

key 对应 AES_KEY。issuerUrls 填账号所属逻辑面板，两个网关列表不含 /gw 或原站子目录。只添加已验证的同站备用入口。SSP 查询参数要随路径一起加密，外层不能带查询。旧全局开关不能代替 SSP 开关。iOS 合作接口保持原入口。

**V3Board** 复制部署步骤到独立目录和服务，更换端口、域名、站点、凭据及 Nginx 上游。设置 ACCESS_PANEL=v3、API_PREFIX=/api/v1、SUBSCRIPTION_PREFIX=/sub。按[配套操作说明](subscription-access-v1.3/OPERATIONS.md)完成迁移、验签及可信代理配置，trusted_proxies 只填具体 IP。分别验证登录、getSubscribe、节点和下载。保留 NEXTIN 原域名及 URI，响应加密单独验收。

**XBoard** 先按[独立池手册](subscription-access-v1.3/XBOARD.md)安装匹配插件，使用[独立实例模板](subscription-access-v1.3/examples/xb-gateway.env.example)和[客户端配置](subscription-access-v1.3/examples/xb-client.json)。另选端口，完成密钥配置后设置 ACCESS_PANEL=xb。禁止公网直达 /xb-access/。确认 Laravel 早期限流 IP 与签名一致。独立池下载成功需上游返回 200 和 X-XB-Pool: 1，网关会移除该内部标记。原生节点与独立池分开验收。

## 8. 验收与排错

```bash
curl -i https://gateway.example.com/gw/probe
curl -i https://gateway.example.com/outside
```

第一条预期 400 缺少 X-IV，第二条预期 404。不要用明文登录路径或真实订阅地址做探测。以下检查才覆盖业务链路。

1. 先测旧包、配置缺失、关闭和非名单账号。保留独立于网关的远程配置通道。面板从 off 到 observe 比对原 UA、模板和节点数量。
2. 只在测试副本切 gray，users 限定测试 ID。两代客户端分别验证登录、二步验证、Cookie、设备续期、普通订阅和主备切换。确认真实 IP 与权限均正确。
3. 再启用 issue，检查新票下载、过期、撤销、重复请求限制及主备一致性。测试错误密钥、错误来源和跨站访问均无法获得专属资源。发现异常停止放量。未完成真机、TLS/CDN 和节点计费撤权验证前不要切 enforce。

| 现象 | 优先检查 |
|---|---|
| 400 | 单个 16 字节 X-IV、AES_KEY、路径编码、SSP 外层查询及重复认证参数 |
| 404 / route | /gw 是否保留、解密后方法和路径、是否误用 /api/* 或 /sub/link |
| 413 | 受保护请求正文上限 4 MiB，另查 Nginx 限制 |
| 503 source unavailable | 直接上游 CIDR、X-Edge-IP 是否单一且有效 |
| 503 TLS required / signature unavailable | 跨机 HTTPS、站点与网关 ID、kid、64 位十六进制密钥 |
| 502 | 服务端口、回源 DNS 和证书、受保护响应 304、XB 独立池成功标记 |
| 面板拒绝或所有用户同一 IP | 核对 peers、时钟、原始 URI、密钥映射和可信代理顺序 |

## 9. 更新、轮换与回滚

- 更新前将二进制和 .env 备份到仅 root 可读的版本目录，保留旧入口。按第 3 节在干净源码目录检出目标提交并测试。安装新文件为 gateway.new，权限与原文件相同，同目录重命名替换后，aaPanel 用户在 Supervisor 中重启对应任务，systemd 用户执行 `systemctl restart gem-ssp`（按实例替换服务名），重复第 8 节。仅修改 .env 也需重启。
- 轮换 HMAC 时先在面板新增 kid 和密钥，更新网关 ACCESS_KID 和 ACCESS_SECRET，验证后待旧请求窗口结束再删除旧项。密钥泄露时立即撤销。AES 变更需协调客户端，建议并行保留旧实例。
- 回退前冻结扩围，先在旧权限体系隔离专属节点及备用源。独立下发[关闭配置](subscription-access-v1.3/examples/ssp-off.json)，停止签发（issue=false），保留验签及网关直到旧设备切回、在途票据过期或撤销。再切 off，恢复匹配的旧二进制和配置，重启并复测。保留数据库、site 和原 UA 设置，不直接删表或清空授权。

更多细节见[验收记录](subscription-access-v1.3/TESTS.md)与[后台操作](subscription-access-v1.3/ADMIN.md)。
