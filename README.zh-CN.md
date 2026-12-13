# Shiki 插件

[English](README.md)

本仓库为漫画书库服务端 [Shiki](https://github.com/MERURUXD/shiki) 提供来源插件。插件通过 Shiki Go SDK 接入上游目录和阅读功能，由 Shiki 以 WASI 模块运行。

## 安装与更新

1. 使用 Shiki 管理员账户，以下方地址添加插件仓库；也可填写其他运营方提供的已签名 `index.json` 的 HTTPS 地址。
2. 从索引中选择并安装插件。
3. 更新时刷新同一仓库，为已安装的插件应用可用更新。

```text
https://raw.githubusercontent.com/MERURUXD/shiki-plugins/dist/index.json
```

Shiki 服务端须能直接或经代理设置访问 `raw.githubusercontent.com`。本仓库签名公钥的指纹为 `SHA256:ZuysRFbeXZfiadi3PgersEFFfvtB8fMEq44GS21t648`。

### 公钥

仅填写地址时，Shiki 经 HTTPS 从索引同目录的 `repo.pub` 取得 Ed25519 公钥并固定。此方式需要接口级别 10 及以上的 Shiki 服务端，并在添加时信任提供文件的一方。

如需核对，另经可信渠道向运营方取得公钥或 `SHA256:` 指纹：添加时填写公钥，或在添加后比对 Shiki 显示的指纹。旧版服务端必须填写公钥。

仓库改用其他密钥签名时，Shiki 保留已固定的公钥，拒绝刷新、安装和更新。向运营方确认后再接受新指纹。

`main` 分支保存插件源代码，签名发布内容由 `dist` 分支提供。管理员也可通过 API 添加和刷新仓库，并安装和更新插件，对应 `POST /api/v1/repos`、`POST /api/v1/repos/{id}/refresh`、`POST /api/v1/plugins` 和 `POST /api/v1/plugins/{id}/update`。[Shiki API 类型](https://github.com/MERURUXD/shiki/blob/main/api/api.go)

## 插件列表

版本和语言取自当前检出代码的 Manifest。**可正式打包**的插件进入正式签名构建。**实验性**插件用于开发和 fixture 验证。**暂停维护**和**已弃用**的条目保留在目录中供参考。可安装的版本以运营方的签名索引为准。

<!-- pluginctl:catalog:start -->

| 来源 | Source Key | 版本 | 语言 | 状态 |
| --- | --- | --- | --- | --- |
| [《崩坏3》IP站](plugins/bh3/) | `bh3` | 1.0.1 | `zh` | 实验性 |
| [拷贝漫画](plugins/copymanga/) | `copymanga` | 1.3.1 | `zh` | 可正式打包 |
| [Digimon Web](plugins/digimonweb/) | `digimonweb-zh` | 1.0.1 | `zh` | 实验性 |
| [咚漫](plugins/dongmanmanhua/) | `dongmanmanhua` | 1.0.1 | `zh` | 实验性 |
| [漫画社](plugins/manhuashe/) | `manhuashe` | 1.0.1 | `zh` | 实验性 |
| [泰拉记事社](plugins/terrahistoricus/) | `terrahistoricus` | 1.0.1 | `zh` | 实验性 |
| [我爱漫画](plugins/woaimanhua/) | `woaimanhua` | 1.0.1 | `zh` | 实验性 |
| [xkcd 中文翻譯](plugins/xkcdtw/) | `xkcdtw` | 1.0.1 | `zh-Hant` | 实验性 |
| [再漫画](plugins/zaimanhua/) | `zaimanhua` | 1.3.1 | `zh` | 可正式打包 |
| [杂志迷](plugins/zazhimi/) | `zazhimi` | 1.0.1 | `zh` | 实验性 |

<!-- pluginctl:catalog:end -->

## 兼容性

使用支持插件所需 ABI 和 Manifest 特性的 Shiki 服务端。构建流程按照固定的 Shiki Runtime revision 验证当前检出版本。各插件的 README 说明备份身份、设置和上游访问限制。实际浏览和阅读取决于上游服务。

## 开发与贡献

运行 `go run ./cmd/pluginctl check` 验证整个仓库。参阅[贡献指南](CONTRIBUTING.md)了解私有依赖访问、Shiki 本地联调、fixture 和发布流程。有仓库权限时，可通过 [GitHub Issues](https://github.com/MERURUXD/shiki-plugins/issues) 报告问题。请提供插件 ID、版本和已移除凭据的复现步骤。

## 许可证

插件代码采用 [Apache License 2.0](LICENSE)。上游归属和来源内容的独立条款见 [NOTICE](NOTICE) 及各插件的 README。
