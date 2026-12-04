// Package sandbox 提供七牛云沙箱服务的 Go SDK，用于管理安全隔离的云端沙箱环境。
//
// 沙箱服务是一款专为 AI Agent 场景设计的运行时基础设施，提供安全隔离的云端环境来执行
// AI 生成的代码。通过系统级隔离机制，确保代码执行不会对宿主系统造成非法访问或篡改。
// 沙箱启动时间低于 200 毫秒，默认存活 5 分钟（最长 1 小时），支持暂停/恢复以持久化
// 文件系统和内存状态。
//
// 更多产品信息请参阅: https://developer.qiniu.com/las/13281/sandbox-overview
//
// # 核心概念
//
//   - Sandbox: 隔离的云端执行环境（轻量级虚拟化），支持 running、paused、killed 三种状态
//   - Template: 预构建的沙箱环境定义，包含基础镜像、依赖、文件和启动命令，实现亚秒级启动
//   - envd: 运行在沙箱内部的 agent 守护进程，通过 ConnectRPC 提供进程管理、文件系统操作和 PTY 终端服务
//
// # 快速开始
//
// 创建客户端并启动沙箱:
//
//	c, err := sandbox.NewClient(&sandbox.Config{
//	    APIKey: os.Getenv("QINIU_API_KEY"),
//	})
//
//	timeout := int32(120)
//	sb, _, err := c.CreateAndWait(ctx, sandbox.CreateParams{
//	    TemplateID: "base",
//	    Timeout:    &timeout,
//	}, sandbox.WithPollInterval(2*time.Second))
//
//	defer sb.Kill(ctx)
//
// # 沙箱生命周期
//
// Client 提供沙箱的创建、连接、查询和生命周期管理:
//
//   - [Client.Create] / [Client.CreateAndWait]: 通过 v1 API 创建沙箱（后者会轮询等待就绪）。
//   - [Client.CreateV2]: 创建启用 Envd 认证的沙箱，默认存活 300 秒。调用返回后可用 [Sandbox.WaitForReady] 等待进入 running 状态。
//   - [Client.Connect]: 连接到已有沙箱，若已暂停则恢复；连接会延长但不会缩短沙箱 TTL
//   - [Client.List]: 列出一页沙箱并返回下一页游标，支持按状态和元数据过滤
//   - [Client.GetInfo] / [Client.GetInjections] / [Client.GetResources]: 查询沙箱状态和配置
//   - [Client.GetMetrics] / [Client.GetLogs]: 查询沙箱运行数据
//   - [Client.UpdateInjections] / [Client.UpdateGitHubToken] / [Client.UpdateGitRepositoryResourceToken]:
//     更新沙箱的注入规则、GitHub 授权令牌和资源令牌
//   - [Client.Kill] / [Client.Pause] / [Client.SetTimeout] / [Client.Refresh]:
//     管理沙箱状态和存活时间
//   - [Client.WaitForReady]: 轮询等待沙箱进入 running 状态
//
// Sandbox 实例提供与已创建实例相关的操作:
//
//   - [Sandbox.GetInfo] / [Sandbox.GetInjections] / [Sandbox.GetResources]: 查询状态和配置
//   - [Sandbox.GetMetrics] / [Sandbox.GetLogs]: 查询运行数据
//   - [Sandbox.UpdateInjections] / [Sandbox.UpdateGitHubToken] / [Sandbox.UpdateGitRepositoryResourceToken]: 更新注入规则和令牌
//   - [Sandbox.Kill] / [Sandbox.Pause] / [Sandbox.SetTimeout] / [Sandbox.Refresh]: 管理状态和存活时间
//   - [Sandbox.WaitForReady]: 轮询等待就绪
//   - [Sandbox.IsRunning]: 通过 envd /health 端点检查沙箱是否可用
//
// 实例的控制面方法自动传入自身 ID，委托给对应的 Client 方法。
// 例如 sb.UpdateGitHubToken(ctx, token) 与 c.UpdateGitHubToken(ctx, sb.ID(), token) 使用相同实现。
// [Client.List] 返回 [SandboxPage]，Items 是当前页的沙箱。
// 从 v7.31.0 升级时，将直接遍历、取长度或按索引访问 List 返回值的代码改为使用 page.Items。
// 将 NextToken 传给下一次 ListParams.NextToken，继续调用同一个 List 方法，直到游标为空。
// 翻页时保留相同的过滤条件：
//
//	params := &sandbox.ListParams{}
//	for {
//	    page, err := c.List(ctx, params)
//	    if err != nil {
//	        log.Fatal(err)
//	    }
//	    for _, item := range page.Items {
//	        fmt.Println(item.SandboxID)
//	    }
//	    if page.NextToken == "" {
//	        break
//	    }
//	    params.NextToken = &page.NextToken
//	}
//
// # 持久快照与恢复
//
// [Client.CreateSnapshot] / [Sandbox.CreateSnapshot] 创建可复用的持久快照，
// [Client.ListSnapshots] 返回快照详情、当前页与 NextToken。[Client.GetInfo] 和 [Client.List]
// 的结果可通过 Source 字段区分沙箱来自普通模板还是快照。每次新捕获（包括同名快照的新版本）都必须使用新
// CreateSnapshotParams.IdempotencyKey；同一次捕获遇到网络中断或等待超时时，用原键和原请求体重试。
// 服务端在捕获完成后保留幂等记录 35 分钟，过期后重用该键可能发起新的捕获。取消客户端等待不会取消已接受的捕获。
// 结果不确定时，用 ListSnapshots 按来源沙箱或名称核对；核对前不要换键发起新捕获。
//
// [Client.PauseWithParams] / [Sandbox.PauseWithParams] 支持 Memory=false，
// 此时仅保存文件系统，恢复会冷启动，进程和内存状态丢失，不能通过流量自动恢复。
// [Client.Connect] 使用 v2 连接接口，ConnectParams.Timeout=0 表示使用服务端默认 300 秒；连接只延长、不缩短 TTL。
// 通过 ConnectParams.Memory=false 可请求从磁盘冷启动暂停的沙箱。恢复含内存的快照时，
// 这样会丢弃内存中尚未刷盘的写入。已运行的沙箱不会因此重启。
// CreateParams.AutoResume 控制流量自动恢复；AutoPauseMemory=false 时不能启用该能力。
//
// [CreateTemplateParams.MaxCPUCount] 为 Firecracker 模板预留最大 vCPU 核数。
// 开通 CPU 选择权限后，使用 [CreateParams.CPUCount] 指定创建时的核数，或使用 [ConnectParams.CPUCount]
// 指定暂停后恢复时的核数。显式指定的核数受模板上限和团队上限约束。
//
// 模板创建参数 MinFreeDiskMB 表示构建后的最小剩余空间，省略时使用团队默认值，
// 显式设为 0 时不为剩余空间扩容，已有文件系统不会缩小。
// MinDiskMB 表示构建后的最小总磁盘大小（MiB），省略或设为 0 时不设置最小值；
// 与 MinFreeDiskMB 同时设置时满足两者要求，已有磁盘不会缩小。
// [Client.ListTemplateTags] 查询模板标签的最新构建分配。
//
// # 命令执行
//
// 通过 [Sandbox.Commands] 在沙箱内执行终端命令:
//
//	// 同步执行
//	result, err := sb.Commands().Run(ctx, "echo hello",
//	    sandbox.WithEnvs(map[string]string{"MY_VAR": "value"}),
//	    sandbox.WithCwd("/tmp"),
//	    sandbox.WithTimeout(5*time.Second),
//	)
//	fmt.Println(result.Stdout)
//
//	// 异步执行（后台命令）
//	handle, err := sb.Commands().Start(ctx, "sleep 30", sandbox.WithTag("bg"))
//	handle.WaitPID(ctx)
//	sb.Commands().Kill(ctx, handle.PID())
//
// Commands 支持实时输出回调（[WithOnStdout] / [WithOnStderr]）、后台命令管理
// （[Commands.Start] / [Commands.List] / [Commands.Kill]）以及标准输入发送
// （[Commands.SendStdin]）。
//
// # Desktop Sandbox
//
// [Client.CreateDesktop] 使用 desktop 模板创建并初始化 Xvfb 和 Xfce 桌面环境。
// [Desktop] 提供截图、屏幕尺寸、鼠标、键盘、窗口查询和应用启动操作：
//
//	allowPublicTraffic := true
//	desktop, err := c.CreateDesktop(ctx, sandbox.DesktopCreateParams{
//	    CreateParams: sandbox.CreateParams{
//	        Network: &sandbox.NetworkConfig{AllowPublicTraffic: &allowPublicTraffic},
//	    },
//	    Resolution: sandbox.ScreenSize{Width: 1024, Height: 768},
//	})
//	defer desktop.Kill(ctx)
//
//	desktop.Open(ctx, "https://developer.qiniu.com")
//	pngData, err := desktop.Screenshot(ctx)
//
// [Desktop.Stream] 管理带随机 VNC 密码的 noVNC 桌面流。默认不会把密码写入 URL；
// 只有显式传入 [DesktopStreamURLOptions.AuthKey] 时才会生成包含密码的 URL。
// URL 查询参数可能被浏览器历史、代理和日志记录，应按敏感凭据处理。
// 当 NetworkConfig.AllowPublicTraffic=false 时，平台要求通过 Header 携带流量访问令牌，
// 浏览器直接打开 noVNC URL 无法附加该 Header，需要由调用方提供鉴权代理。
//
// # 文件系统操作
//
// 通过 [Sandbox.Files] 进行文件读写:
//
//	// 写入和读取文件
//	sb.Files().Write(ctx, "/tmp/hello.txt", []byte("Hello!"))
//	content, err := sb.Files().Read(ctx, "/tmp/hello.txt")
//
//	// 批量写入
//	sb.Files().WriteFiles(ctx, []sandbox.WriteEntry{
//	    {Path: "/tmp/a.txt", Data: []byte("content A")},
//	    {Path: "/tmp/b.txt", Data: []byte("content B")},
//	})
//
//	// 目录操作
//	sb.Files().MakeDir(ctx, "/tmp/mydir")
//	entries, err := sb.Files().List(ctx, "/tmp")
//
//	// 监听目录变更
//	wh, err := sb.Files().WatchDir(ctx, "/tmp/watch", sandbox.WithRecursive(true))
//	for ev := range wh.Events() {
//	    fmt.Printf("event: %s %s\n", ev.Type, ev.Name)
//	}
//
// Filesystem 还提供 [Filesystem.ReadText]、[Filesystem.ReadStream]、
// [Filesystem.Exists]、[Filesystem.GetInfo]、[Filesystem.Rename]、
// [Filesystem.Remove] 等操作。
//
// # PTY 终端
//
// 通过 [Sandbox.Pty] 创建和管理伪终端会话:
//
//	ptyHandle, err := sb.Pty().Create(ctx, sandbox.PtySize{Cols: 80, Rows: 24},
//	    sandbox.WithOnStdout(func(data []byte) { fmt.Print(string(data)) }),
//	)
//	sb.Pty().SendInput(ctx, ptyHandle.PID(), []byte("ls -la\n"))
//	sb.Pty().Resize(ctx, ptyHandle.PID(), sandbox.PtySize{Cols: 120, Rows: 40})
//	sb.Pty().Kill(ctx, ptyHandle.PID())
//
// 已有 PID 可通过 [Pty.ConnectWithOptions] 重新接收实时原始字节：
//
//	ptyHandle, err := sb.Pty().ConnectWithOptions(ctx, pid, &sandbox.PtyConnectOptions{
//	    OnData: func(data []byte) { os.Stdout.Write(data) },
//	})
//	result, err := ptyHandle.WaitContext(ctx)
//
// PTY 的最终 CommandResult.Stdout 包含本次连接收到的全部原始终端字节，包括控制字符。
// 输出会累积在客户端内存中，长时间交互应控制输出量和连接时长。
// ctx 取消或 ptyHandle.Disconnect() 只断开客户端流，不终止远端 PTY；需要结束时显式 Kill。
// 原有 [Pty.Connect] 签名保持不变，也可以通过 Wait 获取本次连接收到的输出。
//
// # 模板管理
//
// Client 提供模板的完整生命周期管理:
//
//   - [Client.ListDefaultTemplates] / [Client.ListTemplates] / [Client.GetTemplate]: 列出和查询模板
//   - [Client.CreateTemplate]: 创建模板（返回 templateID 和 buildID）
//   - [Client.RebuildTemplate]: 在已有模板上创建新的 waiting build（返回新 buildID）
//   - [Client.UpdateTemplate] / [Client.DeleteTemplate]: 更新和删除模板
//   - [Client.StartTemplateBuild] / [Client.WaitForBuild]: 启动构建并等待完成
//   - [Client.GetTemplateBuildStatus] / [Client.GetTemplateBuildLogs]: 查询构建状态和日志
//   - [Client.GetTemplateFiles]: 获取模板构建文件的上传链接
//   - [Client.AssignTemplateTags] / [Client.DeleteTemplateTags]: 管理模板标签
//   - [Client.GetTemplateByAlias]: 通过别名查找模板
//
// 已有模板的重新构建遵循 [Client.RebuildTemplate] → [Client.StartTemplateBuild] →
// [Client.WaitForBuild] 三步流程：先申请一个新的 waiting build，再触发该 build，最后等待完成。
//
// # 网络访问
//
// 沙箱默认允许访问互联网，可通过 [CreateParams] 的 Network 字段配置出站流量规则。
// 使用 [Sandbox.GetHost] 获取外部访问沙箱指定端口的域名。
// 受限服务的调用方可用 [Sandbox.TrafficAccessToken] 读取创建或连接响应中的流量令牌，
// 通过 E2B-Traffic-Access-Token Header 传入。返回空字符串表示响应未提供该令牌，
// 不能使用 envd 认证令牌替代；不要将流量令牌写入日志或公开 URL。
//
// 通过 [CreateParams.Injections] 中的 [SandboxInjectionSpec.EnvironmentVariable] 配置 [VariableInjection]，
// 例如把 API 密钥配置到名为 MY_API_KEY 的环境变量，并把 api.example.com 加到 AllowedHosts。
// 沙箱内读取到的是占位符。出站 HTTPS 代理仅向列出的确切域名发送真实值，默认在请求头中替换，
// 可通过 [VariableInjection.InjectionLocation] 配置请求头和请求体的替换位置。
// [Client.GetInjections] 对环境变量注入仅返回变量名、允许的域名和替换位置。
// 使用 [Client.UpdateInjections] 轮换时，按原变量名重新提供真实值，并传入需要保留的其他用户规则。
//
// # 轮询选项
//
// [Client.CreateAndWait]、[Client.WaitForReady] 和 [Client.WaitForBuild] 支持
// 通过 [PollOption] 自定义轮询行为:
//
//   - [WithPollInterval]: 设置轮询间隔
//   - [WithBackoff]: 启用指数退避
//   - [WithOnPoll]: 注册轮询回调（用于日志或进度展示）
package sandbox
