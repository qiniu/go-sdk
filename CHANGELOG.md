# Changelog

## 7.33.0

* 新增
  * 沙箱支持使用 `CreateV2` 创建启用 Envd 认证的实例，并在创建和连接时指定 CPU 核数。模板创建和查询支持 `MaxCPUCount`。
  * 连接支持从磁盘冷启动，沙箱详情和列表返回创建来源，快照列表返回构建与存储详情。
  * 支持配置、查询和轮换出站 HTTPS 环境变量注入。
* 行为
  * `CreateV2` 仅在服务端返回 `Should-Retry: true` 时重试，沿用相同的幂等键和请求体。`Connect` 也识别服务端的重试指示。v2 创建、连接和快照创建遇到超过 10 秒的服务端重试间隔时直接返回原错误，较短的间隔会保留本地退避。
  * 创建成功但获取 Envd 认证失败时，可从 `CreateSandboxError` 读取沙箱 ID 以便清理。
* 相关 PR
  * https://github.com/qiniu/go-sdk/pull/247

## 7.32.0 (2026-11-19)

* 不兼容变更
  * `sandbox.Client.List(ctx, params)` 的返回值由 `[]sandbox.ListedSandbox` 改为 `*sandbox.SandboxPage`。升级后，用 `page, err := client.List(ctx, params)` 接收结果，检查错误后通过 **`page.Items`** 访问当前页。原来对返回值取长度、按下标访问或遍历的代码，分别改用 `len(page.Items)`、`page.Items[i]` 或 `for _, sb := range page.Items`。
  * 需要翻页时，使用 `params := &sandbox.ListParams{}` 或已有的非空查询参数。保留过滤条件，设置 `params.NextToken = &page.NextToken` 后再次调用 `List`，直到 `page.NextToken` 为空。

* 新增
  * 可通过 `Sandbox.TrafficAccessToken()` 获取访问受限服务的流量令牌。
  * PTY 重连支持指定用户并通过回调接收原始终端字节。`Wait()` 返回本次连接收到的输出，调用 `Disconnect()` 后即可返回，即使输出回调仍在执行。

* 修复
  * 安全沙箱的文件读写使用 envd 访问令牌，跨来源重定向时清除令牌。文件签名 URL 使用服务端要求的 Base64 编码，默认 5 分钟后过期。
  * 使用临时凭据执行 Git clone、pull 或 push 时，禁用该命令继承的 credential helper，避免临时凭据被持久化。

* 相关 PR
  * https://github.com/qiniu/go-sdk/pull/245

## 7.31.0 (2026-11-13)

* 新增
  * storage、storagev2：单文件和批量对象查询返回智能分层转换时间。
* 修复
  * storage：修复单文件和批量对象查询丢失归档直读转换时间的问题。

## 7.30.1

* 新增
  * sandbox: `CreateTemplateParams` 新增 `MinDiskMB`，用于指定构建后的最小总磁盘大小（MiB）；省略或设为 0 时不设置最小值，与 `MinFreeDiskMB` 同时设置时满足两者要求，已有磁盘不会缩小。

* 相关 PR
  * https://github.com/qiniu/go-sdk/pull/242

## 7.30.0

* 新增
  * sandbox: 支持创建持久快照和分页查询快照；创建快照要求显式提供幂等键，同一次捕获的重试复用原键和请求体。
  * sandbox: 支持通过 `PauseWithParams` 仅保存文件系统，并通过 `AutoPauseMemory` 和 `AutoResume` 配置自动暂停与流量自动恢复。
  * sandbox: 支持通过 `ListTemplateTags` 查询模板标签的最新构建分配。
  * sandbox: HTTP 请求注入支持通过 `IfBody` 匹配顶层 JSON 字符串字段，通过 `Body` 覆盖或新增字段。

* 完善
  * sandbox: 连接沙箱改用 v2 Connect 接口，连接只延长、不缩短 TTL；`ConnectParams.Timeout` 为 0 时使用服务端默认的 300 秒。
  * sandbox: 错误解析支持 `error_code`，快照重试支持 `Retry-After`。

* 不兼容变更
  * sandbox: `CreateTemplateParams.DiskSizeMB` 已移除，请迁移至 `MinFreeDiskMB`。新参数表示构建后的最小剩余空间（MiB），省略时使用团队默认值，设为 0 时不为剩余空间扩容；响应中的 `DiskSizeMB` 仍表示实际磁盘大小。

* 相关 PR
  * https://github.com/qiniu/go-sdk/pull/240

## 7.29.0

* 新增
  * sandbox: 支持创建和管理 Desktop Sandbox，提供 Xvfb/Xfce 桌面初始化、截图、屏幕尺寸、鼠标、键盘、窗口和应用操作。
  * sandbox: 支持通过 x11vnc 和 noVNC 启动 Desktop 桌面流，提供随机 VNC 密码认证、自定义端口、窗口 ID 和页面显示选项。
  * examples: 新增 Desktop Sandbox 使用示例，并补充单元测试和真实模板集成测试。

* 相关 PR
  * https://github.com/qiniu/go-sdk/pull/238

## 7.28.1

* 新增
  * sandbox: `Client` 支持通过沙箱 ID 调用 `GetInfo`、`GetMetrics`、`GetLogs`、`Kill`、`Pause`、`Refresh`、`WaitForReady`、`SetTimeout`、`GetInjections`、`UpdateInjections`、`UpdateGitHubToken`、`GetResources` 和 `UpdateGitRepositoryResourceToken`。
  * sandbox: `Sandbox` 提供对应的实例方法，自动传入自身 ID，与 `Client` 共用控制面实现。持有实例时可调用 `sb.GetInfo(ctx)`、`sb.UpdateGitHubToken(ctx, token)`；持有沙箱 ID 时可调用 `client.GetInfo(ctx, sandboxID)`、`client.UpdateGitHubToken(ctx, sandboxID, token)`。

* 完善
  * sandbox: 补充模板构建文件上传链接 API 的文档。

## 7.28.0

* 新增
  * sandbox: 支持查询沙箱已挂载的资源，并按资源 ID 更新 Git 仓库授权令牌
  * sandbox: Kodo 资源支持直接指定 AccessKey 和 SecretKey，省略时继续使用 Client 配置的七牛凭证
  * sandbox: CreateTemplateParams 新增 DiskSizeMB，用于配置模板构建磁盘大小
* 完善
  * sandbox: 模板示例在构建失败时输出完整构建日志，便于定位服务端问题
* 修复
  * storagev2: 修复并发降低批次大小时重置 ticker 的数据竞争

## 7.27.0

* 新增
  * sandbox: 为创建沙箱请求添加幂等键支持，未显式指定时自动生成 UUID
  * sandbox: 为创建和连接沙箱增加可配置的自动重试，支持通过 RetryMax 和 RetryBackoff 控制重试次数与退避策略
* 完善
  * sandbox: 对 408、可重试的 5xx 和网络错误进行带抖动的指数退避重试，并在重试过程中响应 Context 取消
* 行为变更
  * sandbox: Create 和 Connect 默认最多重试 5 次；如需保持单次请求，可将 Config.RetryMax 设为 0
  * sandbox: Config.RetryMax 未设置时可通过 SANDBOX_RETRY_MAX 配置重试次数

## 7.26.18

* 新增
  * sandbox: 支持查询系统默认模板列表
* 完善
  * sandbox: 补充沙箱列表、请求注入与模板管理 API 的测试和示例

## 7.26.17

* 新增
  * sandbox: 支持按模板 ID 或名称过滤沙箱列表，并暴露模板名称与归属信息
  * sandbox: 支持查询和替换运行时请求注入规则，以及更新运行中沙箱的 GitHub 授权令牌
* 完善
  * sandbox: 查询注入规则时返回独立的脱敏类型，避免误用脱敏凭证覆盖真实配置

## 7.26.16

* 修复
  * storagev2: 内置拓扑排序实现，避免 gammazero/toposort v0.1.1 与 v0.2.0 的模块版本冲突

## 7.26.15

* 修复
  * storage: 兼容 CreatedAt 为空的 Bucket 信息响应，避免 time.Parse 失败导致 GetBucketInfo/BucketInfosInRegion 返回错误

## 7.26.14

* 新增
  * sandbox: 支持通过 Header 和 Query 条件限制请求注入规则的匹配范围
  * sandbox: GitHub 凭证注入支持配置 base URL 匹配范围
* 完善
  * examples: 补充 sandbox 请求注入条件匹配示例

## 7.26.13

* 新增
  * sandbox: 支持创建沙箱时挂载 Kodo bucket 资源
* 完善
  * examples: 优化 sandbox resources 示例，支持 Git 仓库与 Kodo bucket 资源独立验证，并提供环境变量示例

## 7.26.12

* 修复
  * sandbox: 修正 GitRepositoryResource 的必填字段说明，并在 SDK 侧校验 URL、MountPath 和 AuthorizationToken 非空

## 7.26.11

* 新增
  * sandbox: 添加 Git 操作 API 支持
  * sandbox: 添加 GitHub 凭证注入与 Git 仓库资源挂载配置支持
* 修复
  * sandbox: 修复 Commands.Connect 因重复关闭 pidCh 导致 panic

## 7.26.10

* 新增
  * sandbox: 添加 RebuildTemplate API，支持重建沙箱模板
* 修复
  * sandbox: apiKeyEditor 同时注入 X-API-Key 与 Authorization: Bearer，兼容更多上游鉴权方式

## 7.26.9

* 新增
  * sandbox: 添加七牛 AI API 注入类型（QiniuInjection），支持七牛网关的 OpenAI/Anthropic 协议兼容注入

## 7.26.8

* 新增
  * sandbox: 调整 injection APIs，引入 InjectionSpec 和 SandboxInjectionSpec，支持 OpenAI、Anthropic、Gemini 与自定义 HTTP 注入
* 完善
  * Makefile: 添加 sync-api-specs 目标，并统一 sandbox 代码生成使用仓库内 api-specs submodule 路径

## 7.26.7

* 新增
  * sandbox: 将 transform rules 重命名为 injection rules，统一 CRUD API、请求/响应类型和示例命名，更准确表达注入规则语义

## 7.26.6

* 新增
  * sandbox: 添加密钥安全功能，创建沙箱可以指定请求变换（RequestTransforms/RequestTransformIds），实现对出站请求的 header 和 query 参数进行安全替换

## 7.26.5
* 新增
  * DNS Resolver 解析 IP 增加 CacheMaxLifetime

## 7.26.4
* 新增
  * sandbox: 添加 WithStdin 选项和 CloseStdin 方法，支持向命令的标准输入写入数据
* 修复
  * sandbox: 修复 envd 认证使用 X-Access-Token header

## 7.26.3
* 修复
  * sandbox: 为 gRPC 流式请求添加 Keepalive-Ping-Interval header，防止代理/LB 断开空闲连接

## 7.26.2
* 新增
  * 添加 AI 编码工具配置（AGENTS.md、doc.go、llms.txt、context7.json）
  * 添加 .agents skills 和 rules，统一多工具配置目录
* 完善
  * 补充和完善各包的 doc.go 包级文档
  * 重写 README.md，完善功能模块和示例说明

## 7.26.1
* 修复
  * 处理 storage 下载时 send on closed channel

## 7.26.0
* 新增
  * 支持 sandbox

## 7.25.6
* 修复
  * pfop 响应字段补全
  * storage v1 包专有云场景 bucket 服务访问问题
  * storage v2 包 data race 问题

## 7.25.5

* 修复
  * storage Region 添加 Bucket 域名

## 7.25.4

* 修复
  * 处理表单上传指定域名不生效问题


## 7.25.3

* 修复
  * 分片上传请求头增加 Content-Length


## 7.25.2

* 优化
  * 简化 Degbug 模式下日志输出
* 修复
  * storage 包上传接口配置 UC 域名未生效
  * 处理 Windows 平台和 gomobile 因 go-sysinfo 依赖导致的兼容性问题
  * 修复删除用户组策略问题
  * 修复 bucket/v4 获取 buckets 不全问题


## 7.25.1

* 修复
  * QVS 录制合并接口

## 7.25.0

* 新增
  * CDN API 支持计量数据类型

## 7.24.0
* 新增
  * 支持工作流模版
  * 在 [storage](github.com/qiniu/go-sdk/v7/storage) 包中支持上传加速
* 优化
  * 超时连接重试机制
  * 域名解析请求机制
  * 域名解析缓存过期机制

## 7.23.0
* 新增
  * 支持上传加速
  * 多媒体处理库 [media](github.com/qiniu/go-sdk/v7/media/apis) 包，提供多媒体处理接口
  * IAM [iam](github.com/qiniu/go-sdk/v7/iam/apis) 包，提供权限管理系统接口
  * 获取下载 URL 的实用方法
  * 提供文件夹分享接口
* 修复
  * `downloader.DownloadDirectory` 下载根目录出错的 Bug

## 7.22.0
* 新增
  * 新版存储客户端库 storagev2 包，包含
    * 新的 [uploader](github.com/qiniu/go-sdk/v7/storagev2/uploader) 包设计，提供更好的对象上传接口
    * 新的 [downloader](github.com/qiniu/go-sdk/v7/storagev2/downloader) 包设计，提供更好的对象下载接口
    * 新的 [objects](github.com/qiniu/go-sdk/v7/storagev2/objects) 包设计，提供更好的对象管理接口
  * 为 HTTP 客户端新增防劫持能力
* 调整
  * 查询区域主备域名
* 修复
  * Go SDK v7.21.1 可能出现崩溃的问题

## 7.21.1
* 修复
  * 修复通过 ResumeUploaderV2 上传的文件无法正确设置 Content-Type 的问题

## 7.21.0
* 新增
  * 统一环境变量和配置文件
  * 新版存储客户端库 storagev2 包，包含
    * 新的 [resolver](github.com/qiniu/go-sdk/v7/storagev2/resolver) 包设计，可以为 HTTP 客户端指定域名解析器
    * 新的 [chooser](github.com/qiniu/go-sdk/v7/storagev2/chooser) 包设计，可以为 HTTP 客户端选择成功率较高的 IP 地址
    * 新的 [backoff](github.com/qiniu/go-sdk/v7/storagev2/backoff) 包设计，可以为 HTTP 客户端指定重试退避时长
    * 新的 [retrier](github.com/qiniu/go-sdk/v7/storagev2/retrier) 包设计，可以为 HTTP 客户端指定重试策略
    * 为 HTTP 客户端新增 uplog 机制

## 7.20.2
* 修复
  * 修复通过 FormUploader 上传的文件无法正确设置 Content-Type 的问题

## 7.20.1
* 新增
  * 获取区域 API 支持单独配置 UC 域名
  * BucketManager List Bucket 接口支持返回文件的 parts

## 7.20.0
* 新增
  * 新版存储客户端库 storagev2 包，包含
    * 新的 [region](github.com/qiniu/go-sdk/v7/storagev2/region) 包设计，使用新的 `RegionsProvider` 和 `EndpointsProvider` 接口替代之前的 `Region` 结构体
    * 新的 [credentials](github.com/qiniu/go-sdk/v7/storagev2/credentials) 包设计，使用新的 `CredentialsProvider` 接口替代之前的 `Credentials` 结构体
    * 新的 [uptoken](github.com/qiniu/go-sdk/v7/storagev2/uptoken) 包设计，使用新的 `PutPolicy` 结构体，使用新的 `UpTokenProvider` 接口替代之前用字符串表示上传凭证的方式
    * 新的 [apis](github.com/qiniu/go-sdk/v7/storagev2/apis) 包设计，使用新的 `Storage` 结构体调用七牛 Kodo API

## 7.19.1
* 新增
  * PutPolicy 添加 transform 相关字段

## 7.19.0
* 新增
  * 支持归档直读存储


## 7.18.1
* 调整
  * PutPolicy 的 DetectMime 支持配置为 -1

## 7.18.0
* 新增
  * BucketManager  支持下载
  * BucketManager 支持获取和修改对象 meta data
  * 上传和下载支持单链限速
* 优化
  * 区域缓存信息 ID 和查询域名相关

## 7.17.1
* 优化
  * 调整在获取 Bucket 所在区域服务域名时的主备域名顺序
* 调整
  * 移除内置的亚太-首尔区域

## 7.17.0
* 优化
  * 对象存储，UC 服务相关请求支持主备重试

## 7.16.0
* 新增
    * 对象存储，`BucketManager` `BucketsV4` 获取该用户的指定区域内的空间信息，注意该 API 以分页形式返回 Bucket 列表
    * 对象存储，`BucketManager` `SetRemark` 设置空间的备注信息
* 更新
    * 对象存储，`BucketManager` `GetBucketInfo` 返回空间的备注信息

## 7.15.0
* 优化
    * 表单上传 Put 方法的 PutExtra 参数，支持传入 nil
    * Bucket 镜像源/配额方法内部请求使用 UC 域名
    * `BucketManager` `ListBucket` 和 `ListBucketContext` 方法内部接口由 /v2/list 调用调整为 /list
* 新增
    * `BucketManager` 新增批量方法 `BatchWithContext`
    * `BucketManager` 增加 Bucket 列举方法 `ListFileWithContext`

## 7.14.0
* Go SDK  对七牛回调请求的鉴权验证函数支持 Qiniu 签名
* UploadMananger 支持双活区域
* 优化分片上传 ctx 超时检测
* 表单 / 分片 v1 / 分片 v2 上传支持主备域名重试逻辑。
* 表单上传支持配置重试次数
* 处理 Config 配置固定 Region， 但不生效的问题(配置 Zone 生效)
* 移除雾存储区域：华东一区
* 增加亚太-首尔区域固定 Region

## 7.13.0
* 对象存储，管理类 API 发送请求时增加 [X-Qiniu-Date](https://developer.qiniu.com/kodo/3924/common-request-headers) （生成请求的时间） header

## 7.12.1
* 对象存储，补充 Stat API 可查看对象元数据信息

## 7.12.0
* 对象存储，新增支持 [深度归档存储类型](https://developer.qiniu.com/kodo/3956/kodo-category#deep_archive)
* 对象存储，全面支持 Qiniu 签名

## 7.11.1
* 优化容器环境下 pod 当前内存工作集 (working set) 使用量

## 7.11.0
* 新增直播云服务端管理能力，包括：直播空间管理、域名管理、推拉流地址管理、直播流管理和统计数据查询 API


## 7.10.1
* 优化了分片上传内存占用
* 修复部分已知问题

## 7.10.0
* 增加了 PutWithoutKeyAndSize API，在上传时支持可不指定 size 和 key
* 修复了 已知 UcQuery 解析问题
## 7.9.8
* 补充了查询 object 元信息返回部分字段

## 7.9.7
* 修复了表单上传 FormUploader 在内部重试情况下的已知问题

## 7.9.6
* 在需要指定存储服务 host 情况下兼容了只配置域名和同时指定域名和访问 protocol 的问题

## 7.9.5
优化几个已知小问题
* 支持指定空间管理域名，默认是公有云地址
* 支持下载 escape 编码文件
* 优化对一些错误情况处理

## 7.9.4
* 兼容不同格式上传token

## 7.9.3
* 修复在复用上传token时，过期时间叠加问题

## 7.9.2
* UploadPartInfo 结构体公开使用，可用于定制分片上传过程
* 保持兼容支持上传API extra.UpHost参数

## 7.9.1
* 修复buckets api 已知问题

## 7.9.0
* 从 github.com/qiniu/api.v7 迁移至 github.com/qiniu/go-sdk
