# 拷贝漫画与再漫画：兼容范围

| 能力 | 拷贝漫画 | 再漫画 |
| --- | --- | --- |
| 在浏览器打开作品 | 使用设置中的线路，书库 URL 不变 | 使用上游的移动版详情页，书库 ID 不变 |
| 章节图片 | 按上游页序 | Shiki 宿主在缓存的页表已过期时重取并重试一次；插件不保存凭据或自行代理图片 |
| 章末吐槽 | 文本页，可倒序、按 Go/RE2 正则屏蔽；这些设置不改漫画页顺序 | 维持原有文本页开关 |
| 来源站账户 | 不迁移 copy20 的账户与远端书柜 | 管理员登录或填令牌，令牌过期后手动换取；不保存密码 |
| 隐藏章节 | 不在共享源目录中做；需要读者级展示过滤，以免影响同步和既有进度 | 不适用 |

## Copy20 备份

[发布索引][index]列出的 ID 是 `6696312508930833206`。在同一固定提交中核对了两种章节身份：

- 当前发布的 [v1.6.88 APK][apk]：普通作品为 `/comic/<path_word>`，普通章节为 `<path_word>/chapter/<uuid>`。也可能有独立的评论伪章节，不是普通图页。
- 随仓库提供的 [1.4.52 Tachidesk Smali][smali]：普通章节为 `/comic/<path_word>/chapter/<uuid>`，前面多了 `/comic/`。

两个图页入口都能解析，但 Shiki 刷新按完整章节 URL 做身份匹配，不能靠页面能打开就宣称进度兼容。不能直接把该 ID 加到清单。后续应在导入、认领已有来源、刷新三条路径验证同一作品下相同 `path_word` 和 `uuid` 的等价形式；同时检查不同 UUID、评论伪章节不会被合并。现有 Copy3000 源 ID 和导出行为不变。

[index]: https://github.com/LittleSurvival/copymanga-copy20/blob/cdead965d37cdd54e27ec974686aff4a9ee47d3d/index.min.json
[apk]: https://github.com/LittleSurvival/copymanga-copy20/blob/cdead965d37cdd54e27ec974686aff4a9ee47d3d/apk/tachiyomi-zh.copymanga-v1.6.88.apk
[smali]: https://github.com/LittleSurvival/copymanga-copy20/blob/cdead965d37cdd54e27ec974686aff4a9ee47d3d/smali/1.4.52-copy20-tachidesk/smali/eu/kanade/tachiyomi/extension/zh/copymanga/ChapterDto.smali
