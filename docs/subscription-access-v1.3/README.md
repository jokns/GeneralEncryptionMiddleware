# 订阅访问 v1.3 开发与交付索引

本次提交为联合评审草稿。六个分支隔离，均未合并，未发布客户端，未部署生产。原有站点配置保留。XBoard 原生节点只观察，新增[独立池与统一网关](XBOARD.md)，默认关闭。验收范围见[测试报告](TESTS.md)，待验证项不能视为放量通过。

| 模块 | 默认分支与核对基线 | 开发分支 | 变更 |
|---|---|---|---|
| [V3Board #22](https://github.com/jokns/v3board/pull/22) | master · 2bb54a1bc9cc8078d72d8eaac7eea8b354f325df | feat/access-v13-v3board | 票据、NEXTIN 前置校验、节点及源、管理页 |
| [网关 #1](https://github.com/jokns/GeneralEncryptionMiddleware/pull/1) | main · f97b791feb82dc5eab0afbcef07f08dd16095570 | feat/access-v13-GeneralEncryptionMiddleware | 受控回源、签名、IP、测试向量 |
| [SSP #2](https://github.com/jokns/SSPanel-Metron-Next/pull/2) | main · 2a1297ff54f9502cdba0d86bb356ebb001d663ff | feat/access-v13-SSPanel-Metron-Next | 两种会话、续期绑定、主备链接与节点过滤 |
| [XB 插件 #3](https://github.com/jokns/xb-plugins/pull/3) | main · dcda08bc10a90117ef464a1c0c98bdb996a802fd | feat/access-v13-xb-plugins | 1.1.0 独立池、网关鉴权、迁移和安装包 |
| [Atlas 1.0 #20](https://github.com/jokns/atlas-app/pull/20) | main · 475696d58cfbf47b2d0cb8c34f68140d83bf30e8 | feat/access-v13-atlas-app | Dart 配置、设备请求、临时订阅传输 |
| [Atlas 2.0 #101](https://github.com/jokns/atlas-app-20/pull/101) | main · 79d28d0e63f36c13fda86ef8cce7037ce3ae06b8 | feat/access-v13-atlas-app-20 | Rust 传输、会话、FFI、候选地址与管理编辑器 |

[维护者指南](DEVELOPMENT.md) 说明调用顺序、字段契约、兼容修正和扩展点。[安装升级与回退](OPERATIONS.md) 说明数据库、可信 IP、网关、客户端开关和停止条件。[后台手册](ADMIN.md) 附操作截图、策略矩阵与排查入口。[验收记录](TESTS.md) 列出命令、实际结果和剩余工作。[示例目录](examples/) 仅供隔离测试。

六库在 docs/subscription-access-v1.3/ 保留同一份说明。后续修改跨库协议时，同时更新受影响分支的契约、示例和向量，PR 中注明兼容窗口、最低依赖和回退路径。禁止把日常运维密钥、用户订阅、线上样本或真实设备凭据放入文档和测试。
