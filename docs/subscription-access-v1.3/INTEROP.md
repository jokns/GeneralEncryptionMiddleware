# 两代 Atlas 路径与 SSP 网关互操作补测

关联 [全套验收记录](TESTS.md)。测试基于 Atlas 1.0 65ab955、Atlas 2.0 d639606、网关 6b9677a 和 SSP e6a5b31。均使用隔离测试配置与本机回环，不访问外部网关或生产源站。

## 目标和结果

在标准 tests/contract.sh 搭建的隔离服务上，额外把请求路径和 IV 的生成端替换成 Flutter 测试调用的 Dart MetronGateway 与直接链接 proxy-panel 的 Rust MetronGateway。使用独立测试脚本把候选 URL 的目标映射到回环测试入口，保留生成的路径与 IV。下载前由测试服务签发真实短票，测试完成后清除临时票据。没有修改实际客户端的证书验证或地址白名单。

| 操作 | 1.0 | 2.0 | 面板校验 |
|---|---|---|---|
| POST /auth/login | 通过 | 通过 | 读取原生平台表单字段 |
| POST /auth/device/refresh | 通过 | 通过 | 收到 id、refresh、next |
| GET /getuserinfo | 通过 | 通过 | 已验证 Cookie 摘要，签发带命名空间的短票 |
| 主下载 | 通过 | 通过 | 身份为 1，保留 clash=1&k=a%2Bb |
| 备用下载 | 通过 | 通过 | 使用相同有效票，重新生成 IV，不发送登录 Cookie |

每代 5 个候选的 IV 均不同。网关解密、受控回源、PHP 验签、Redis 防重放与票据兑换使用实际实现。登录响应和用户绑定使用 tests/panel_fixture.php 合成路由。同一回环服务模拟两个已授权下载域名，不覆盖真实 DNS、TLS、证书、反向代理、移动端网络栈、重定向、故障切换时序和服务端并行压力。

## 复测方法

1. 运行 [测试报告](TESTS.md) 中的网关 HTTP 合同测试和两代各自的 gateway 测试。默认脚本使用 Python 生成合成报文。上述补测还使用了工作区临时适配脚本。
2. 在相同夹具中令 issuer 为 https://issuer.test/root，配置 API、下载、备用三个独立的 .test 地址，pathPrefix 取 /gw。使用夹具的合成路径密钥。绝不使用正式凭据。
3. 两端都按上表前三条路径生成 API 候选。Dart 用 route，Rust 用 route 和 downloads。Rust 下载候选的 metron-iv 片段只供本地提取，网络请求用 X-IV 传值。检查实际目标域名后将测试请求映射到本地夹具，不能把测试 Cookie 发送到外部。
4. 用夹具返回的本次短票组装 /root/link/ 路径并保留原查询。主备只发 X-IV，检查身份、查询、Cookie 缺失与独立 IV。测试端不要记录完整链接、会话和票据。

另行复跑 Atlas 1.0 的 sspanel_subscription_config_test.dart 与 sspanel_metron_config_test.dart，两份配置测试共 45 项通过。网关 go vet ./... 通过。
