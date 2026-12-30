# 可信回源 v1

每实例仅服务一个后端。ACCESS_PANEL 留空时不签名。SSP 专用实例设置 ssp，V3Board 用 v3。配置 ACCESS_SITE、ACCESS_GATEWAY、ACCESS_KID、ACCESS_SECRET（服务器间独立 32 字节随机值的 64 位十六进制），AES_KEY 为客户端路径密钥。跨机 BACKEND_API_URL 使用 HTTPS。PATH_PREFIX=/gw，原站子目录只出现在 BACKEND_API_URL。SSP 无 API_PREFIX，禁止 /api/*。支付回调与普通代理不签名。额外静态路由 ACCESS_ROUTES 以逗号分隔，例 GET /custom-sub。预检不认证。

直连取 TCP。ACCESS_PROXY_CIDRS 只列直接上游 CIDR，要求上游覆盖 X-Edge-IP。ACCESS_CF_CIDRS 只列已经隔离、本域专用的 Cloudflare 入口 CIDR，读取单值 CF-Connecting-IP。不要使用全网 CIDR。回源端只允许本站受控网关并保留请求目标和传输对端。

签名顺序为版本、网关 ID、密钥 ID、站点、IP、来源、Unix 秒、随机 nonce、方法、原始 RequestURI、正文 SHA256、Authorization SHA256、Cookie SHA256、IV、面板类型。摘要为小写十六进制。各字段前置 4 字节大端字节数，以十六进制解码的密钥做 HMAC-SHA256。先在面板加入新 kid，后切换网关，过时间窗移除旧 kid。紧急撤销直接移除。不要记录 URI 或凭据。

ACCESS_VECTOR=/absolute/test.json go test -count=1 ./... 生成合成向量，使用测试密钥 01 重复 32 次。使用配套 SSP 测试运行跨语言验证。
