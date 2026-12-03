package sandbox

import (
	"time"

	"github.com/qiniu/go-sdk/v7/sandbox/internal/apis"
)

// ---------------------------------------------------------------------------
// SDK 自有类型 — 沙箱相关
// ---------------------------------------------------------------------------

// Metadata 沙箱自定义元数据（key-value）。
type Metadata map[string]string

// NetworkConfig 沙箱网络配置。
type NetworkConfig struct {
	// AllowOut 允许的出站流量 CIDR 列表。
	AllowOut *[]string

	// AllowPublicTraffic 是否允许公共流量访问沙箱 URL。
	AllowPublicTraffic *bool

	// DenyOut 拒绝的出站流量 CIDR 列表。
	DenyOut *[]string

	// MaskRequestHost 用于沙箱请求的 host 掩码。
	MaskRequestHost *string
}

// SandboxState 沙箱状态。
type SandboxState string

// 沙箱状态常量。
const (
	StateRunning SandboxState = "running"
	StatePaused  SandboxState = "paused"
)

// CreateParams 创建沙箱的请求参数。
type CreateParams struct {
	// TemplateID 模板 ID（必填）。
	TemplateID string

	// CPUCount 显式指定在线 vCPU 核数。nil 使用服务端默认值，显式设置需要账号开通 CPU 选择权限。
	CPUCount *int32

	// Timeout 沙箱超时时间（秒），可选。
	Timeout *int32

	// AutoPause 超时后自动暂停，可选。
	AutoPause *bool

	// AutoPauseMemory 超时自动暂停时是否保存内存，默认 true；false 时恢复会冷启动。
	AutoPauseMemory *bool

	// AutoResume 暂停后通过流量自动恢复的配置，不能与 AutoPauseMemory=false 同用。
	AutoResume *AutoResumeConfig

	// AllowInternetAccess 允许沙箱访问互联网，可选。
	AllowInternetAccess *bool

	// Secure 控制 Create 的安全通信模式。CreateV2 始终使用 Envd 认证，不能设为 false。
	Secure *bool

	// EnvVars 环境变量，可选。
	EnvVars *map[string]string

	// Metadata 自定义元数据，可选。
	Metadata *Metadata

	// MCP 沙箱使用的 MCP 服务配置，可选。
	MCP *map[string]any

	// Network 网络配置，可选。
	Network *NetworkConfig

	// Injections 针对出站 HTTPS 请求的注入规则列表，可选。
	// 每项可引用已保存的注入规则 ID，或直接指定注入配置。
	Injections *[]SandboxInjectionSpec

	// Resources 沙箱启动前需挂载的资源列表，可选。
	// 平台会在沙箱启动前完成资源物化（如 GitHub 仓库克隆）。
	Resources *[]SandboxResourceSpec

	// IdempotencyKey 幂等键，可选。默认自动生成。
	// 同一团队内重试不确定的请求时使用相同的 Key 和请求体，
	// 可保证不会重复创建沙箱。
	IdempotencyKey string
}

func (p CreateParams) hasKodoResource() bool {
	if p.Resources == nil {
		return false
	}
	for _, resource := range *p.Resources {
		if resource.Kodo != nil && resource.Kodo.AccessKey == nil && resource.Kodo.SecretKey == nil {
			return true
		}
	}
	return false
}

// AutoResumeConfig 暂停沙箱的流量自动恢复配置。
type AutoResumeConfig struct {
	// Enabled 是否启用，默认 false。
	Enabled bool
}

// PauseParams 暂停沙箱的请求参数。
type PauseParams struct {
	// Memory 是否保存内存，默认 true。false 时仅保存文件系统，恢复会丢失进程和内存状态，且不能通过流量自动恢复。
	Memory *bool

	// RequireHealthyGuest 要求暂停前检查沙箱内系统的健康状态。当前服务端返回 501，且不会暂停沙箱。
	RequireHealthyGuest *bool
}

// ConnectParams 连接沙箱的请求参数。
type ConnectParams struct {
	// Timeout 超时时间（秒）；0 表示使用服务端默认值 300 秒。
	Timeout int32

	// CPUCount 指定恢复后的在线 vCPU 核数，需要账号开通 CPU 选择权限。正在运行的沙箱只接受当前核数。
	CPUCount *int32

	// Memory 为 false 时从磁盘冷启动暂停的沙箱，并丢弃内存及未刷盘的写入。nil 使用服务端默认的恢复方式。
	// 连接正在运行的沙箱时不会重启。
	Memory *bool
}

// RefreshParams 延长沙箱存活时间的请求参数。
type RefreshParams struct {
	// Duration 延长的秒数，可选。
	Duration *int
}

// ListParams 列出沙箱的查询参数，支持分页和状态过滤。
type ListParams struct {
	// Metadata 用于过滤沙箱的元数据查询（如 "user=abc&app=prod"）。
	Metadata *string

	// Template 按一个或多个模板 ID 或名称过滤沙箱，最多 20 个值。
	Template *[]string

	// State 按一个或多个状态过滤沙箱。
	State *[]SandboxState

	// NextToken 分页游标。
	NextToken *string

	// Limit 每页最大返回数。
	Limit *int32
}

// SandboxPage 沙箱列表的一页结果。
type SandboxPage struct {
	// Items 当前页的沙箱。
	Items []ListedSandbox
	// NextToken 下一页游标，空字符串表示没有下一页。
	NextToken string
}

// GetMetricsParams 获取沙箱指标的查询参数。
type GetMetricsParams struct {
	// Start 起始时间的 Unix 时间戳（秒）。
	Start *int64

	// End 结束时间的 Unix 时间戳（秒）。
	End *int64
}

func (p *GetMetricsParams) toAPI() *apis.GetSandboxMetricsParams {
	if p == nil {
		return nil
	}
	return &apis.GetSandboxMetricsParams{
		Start: p.Start,
		End:   p.End,
	}
}

// GetLogsParams 获取沙箱日志的查询参数。
type GetLogsParams struct {
	// Start 日志起始时间的毫秒级时间戳。
	Start *int64

	// Limit 返回的最大日志条数。
	Limit *int32
}

func (p *GetLogsParams) toAPI() *apis.GetSandboxLogsParams {
	if p == nil {
		return nil
	}
	return &apis.GetSandboxLogsParams{
		Start: p.Start,
		Limit: p.Limit,
	}
}

// GetSandboxesMetricsParams 批量获取沙箱指标的查询参数。
type GetSandboxesMetricsParams struct {
	// SandboxIds 要获取指标的沙箱 ID 列表。
	SandboxIds []string
}

func (p *GetSandboxesMetricsParams) toAPI() *apis.GetSandboxesMetricsParams {
	if p == nil {
		return nil
	}
	return &apis.GetSandboxesMetricsParams{
		SandboxIds: p.SandboxIds,
	}
}

// SandboxInfo 沙箱详细信息。
type SandboxInfo struct {
	SandboxID   string
	TemplateID  string
	ClientID    string
	Alias       *string
	Domain      *string
	State       SandboxState
	CPUCount    int32
	MemoryMB    int32
	DiskSizeMB  int32
	EnvdVersion string
	StartedAt   time.Time
	EndAt       time.Time
	Metadata    *Metadata
	// Source 表示创建沙箱所用的模板类型。服务端无法确定时为 nil。
	Source *SandboxCreationSource
}

// SandboxCreationSource 表示创建沙箱所用的基础模板类型。
// 在普通模板下追加的快照构建仍归为 template。暂停和恢复不会改变来源。
type SandboxCreationSource string

const (
	// SandboxCreationSourceTemplate 表示来源是普通模板。
	SandboxCreationSourceTemplate SandboxCreationSource = "template"
	// SandboxCreationSourceSnapshot 表示来源是持久快照模板。
	SandboxCreationSourceSnapshot SandboxCreationSource = "snapshot"
)

// ListedSandbox 沙箱列表中的条目。
type ListedSandbox struct {
	SandboxID   string
	TemplateID  string
	ClientID    string
	Alias       *string
	State       SandboxState
	CPUCount    int32
	MemoryMB    int32
	DiskSizeMB  int32
	EnvdVersion string
	StartedAt   time.Time
	EndAt       time.Time
	Metadata    *Metadata
	// Source 表示创建沙箱所用的模板类型。服务端无法确定时为 nil。
	Source *SandboxCreationSource
}

// SandboxMetric 沙箱资源指标。
type SandboxMetric struct {
	CPUCount      int32
	CPUUsedPct    float32
	MemTotal      int64
	MemUsed       int64
	DiskTotal     int64
	DiskUsed      int64
	Timestamp     time.Time
	TimestampUnix int64
}

// SandboxLogs 沙箱日志。
type SandboxLogs struct {
	Logs       []SandboxLog
	LogEntries []SandboxLogEntry
}

// SandboxLog 沙箱日志条目。
type SandboxLog struct {
	Line      string
	Timestamp time.Time
}

// SandboxLogEntry 结构化沙箱日志条目。
type SandboxLogEntry struct {
	Level     LogLevel
	Message   string
	Fields    map[string]string
	Timestamp time.Time
}

// SandboxesWithMetrics 批量沙箱指标数据。
type SandboxesWithMetrics struct {
	Sandboxes map[string]SandboxMetric
}

// ---------------------------------------------------------------------------
// 转换函数 — apis → SDK
// ---------------------------------------------------------------------------

func sandboxInfoFromAPI(d *apis.SandboxDetail) *SandboxInfo {
	if d == nil {
		return nil
	}
	info := &SandboxInfo{
		SandboxID:   d.SandboxID,
		TemplateID:  d.TemplateID,
		ClientID:    d.ClientID,
		Alias:       d.Alias,
		Domain:      d.Domain,
		State:       SandboxState(d.State),
		CPUCount:    d.CPUCount,
		MemoryMB:    d.MemoryMB,
		DiskSizeMB:  d.DiskSizeMB,
		EnvdVersion: d.EnvdVersion,
		StartedAt:   d.StartedAt,
		EndAt:       d.EndAt,
		Source:      (*SandboxCreationSource)(d.Source),
	}
	if d.Metadata != nil {
		m := Metadata(*d.Metadata)
		info.Metadata = &m
	}
	return info
}

func listedSandboxFromAPI(a apis.ListedSandbox) ListedSandbox {
	ls := ListedSandbox{
		SandboxID:   a.SandboxID,
		TemplateID:  a.TemplateID,
		ClientID:    a.ClientID,
		Alias:       a.Alias,
		State:       SandboxState(a.State),
		CPUCount:    a.CPUCount,
		MemoryMB:    a.MemoryMB,
		DiskSizeMB:  a.DiskSizeMB,
		EnvdVersion: a.EnvdVersion,
		StartedAt:   a.StartedAt,
		EndAt:       a.EndAt,
		Source:      (*SandboxCreationSource)(a.Source),
	}
	if a.Metadata != nil {
		m := Metadata(*a.Metadata)
		ls.Metadata = &m
	}
	return ls
}

func listedSandboxesFromAPI(a []apis.ListedSandbox) []ListedSandbox {
	if a == nil {
		return nil
	}
	result := make([]ListedSandbox, len(a))
	for i, s := range a {
		result[i] = listedSandboxFromAPI(s)
	}
	return result
}

func sandboxMetricFromAPI(a apis.SandboxMetric) SandboxMetric {
	return SandboxMetric{
		CPUCount:      a.CPUCount,
		CPUUsedPct:    a.CPUUsedPct,
		MemTotal:      a.MemTotal,
		MemUsed:       a.MemUsed,
		DiskTotal:     a.DiskTotal,
		DiskUsed:      a.DiskUsed,
		Timestamp:     a.Timestamp,
		TimestampUnix: a.TimestampUnix,
	}
}

func sandboxMetricsFromAPI(a []apis.SandboxMetric) []SandboxMetric {
	if a == nil {
		return nil
	}
	result := make([]SandboxMetric, len(a))
	for i, m := range a {
		result[i] = sandboxMetricFromAPI(m)
	}
	return result
}

func sandboxLogsFromAPI(a *apis.SandboxLogs) *SandboxLogs {
	if a == nil {
		return nil
	}
	result := &SandboxLogs{
		Logs:       make([]SandboxLog, 0, len(a.Logs)),
		LogEntries: make([]SandboxLogEntry, 0, len(a.LogEntries)),
	}
	for _, l := range a.Logs {
		result.Logs = append(result.Logs, SandboxLog{Line: l.Line, Timestamp: l.Timestamp})
	}
	for _, e := range a.LogEntries {
		result.LogEntries = append(result.LogEntries, SandboxLogEntry{
			Level:     LogLevel(e.Level),
			Message:   e.Message,
			Fields:    e.Fields,
			Timestamp: e.Timestamp,
		})
	}
	return result
}

func sandboxesWithMetricsFromAPI(a *apis.SandboxesWithMetrics) *SandboxesWithMetrics {
	if a == nil {
		return nil
	}
	result := &SandboxesWithMetrics{Sandboxes: make(map[string]SandboxMetric, len(a.Sandboxes))}
	for k, v := range a.Sandboxes {
		result.Sandboxes[k] = sandboxMetricFromAPI(v)
	}
	return result
}

// ---------------------------------------------------------------------------
// 转换函数 — SDK → apis
// ---------------------------------------------------------------------------

func (p *CreateParams) toAPI() (apis.CreateSandboxJSONRequestBody, error) {
	body := apis.CreateSandboxJSONRequestBody{
		TemplateID:          p.TemplateID,
		CPUCount:            p.CPUCount,
		Timeout:             p.Timeout,
		AutoPause:           p.AutoPause,
		AutoPauseMemory:     p.AutoPauseMemory,
		AllowInternetAccess: p.AllowInternetAccess,
		Secure:              p.Secure,
	}
	if p.MCP != nil {
		mcp := apis.Mcp(*p.MCP)
		body.Mcp = &mcp
	}
	if p.AutoResume != nil {
		body.AutoResume = &apis.SandboxAutoResumeConfig{Enabled: p.AutoResume.Enabled}
	}
	if p.EnvVars != nil {
		ev := apis.EnvVars(*p.EnvVars)
		body.EnvVars = &ev
	}
	if p.Metadata != nil {
		m := apis.SandboxMetadata(*p.Metadata)
		body.Metadata = &m
	}
	if p.Network != nil {
		body.Network = &apis.SandboxNetworkConfig{
			AllowOut:           p.Network.AllowOut,
			AllowPublicTraffic: p.Network.AllowPublicTraffic,
			DenyOut:            p.Network.DenyOut,
			MaskRequestHost:    p.Network.MaskRequestHost,
		}
	}
	if p.Injections != nil {
		siList := make([]apis.SandboxInjection, len(*p.Injections))
		for i, spec := range *p.Injections {
			si, err := sandboxInjectionSpecToAPI(spec)
			if err != nil {
				return body, err
			}
			siList[i] = si
		}
		body.Injections = &siList
	}
	if p.Resources != nil {
		list := make([]apis.SandboxResource, len(*p.Resources))
		for i, spec := range *p.Resources {
			r, err := sandboxResourceSpecToAPI(spec)
			if err != nil {
				return body, err
			}
			list[i] = r
		}
		body.Resources = &list
	}
	return body, nil
}

func createV2Body(body apis.CreateSandboxJSONRequestBody) apis.CreateSandboxV2JSONRequestBody {
	result := apis.CreateSandboxV2JSONRequestBody{
		AllowInternetAccess: body.AllowInternetAccess,
		AutoPause:           body.AutoPause,
		AutoPauseMemory:     body.AutoPauseMemory,
		AutoResume:          body.AutoResume,
		CPUCount:            body.CPUCount,
		EnvVars:             body.EnvVars,
		Injections:          body.Injections,
		Mcp:                 body.Mcp,
		Metadata:            body.Metadata,
		Resources:           body.Resources,
		TemplateID:          body.TemplateID,
		Timeout:             body.Timeout,
	}
	if network := body.Network; network != nil {
		result.Network = &apis.SandboxCreateNetworkV2{
			AllowPublicTraffic: network.AllowPublicTraffic,
			AllowOut:           network.AllowOut,
			DenyOut:            network.DenyOut,
			MaskRequestHost:    network.MaskRequestHost,
		}
	}
	return result
}

func (p *ConnectParams) toAPI() apis.ConnectSandboxV2JSONRequestBody {
	body := apis.ConnectSandboxV2JSONRequestBody{CPUCount: p.CPUCount, Memory: p.Memory}
	if p.Timeout != 0 {
		body.Timeout = &p.Timeout
	}
	return body
}

func (p *RefreshParams) toAPI() apis.RefreshSandboxJSONRequestBody {
	return apis.RefreshSandboxJSONRequestBody{
		Duration: p.Duration,
	}
}

func (p *ListParams) toAPI() *apis.ListSandboxesV2Params {
	if p == nil {
		return nil
	}
	params := &apis.ListSandboxesV2Params{
		Metadata:  p.Metadata,
		NextToken: p.NextToken,
		Limit:     p.Limit,
		Template:  p.Template,
	}
	if p.State != nil {
		states := make([]apis.SandboxState, len(*p.State))
		for i, s := range *p.State {
			states[i] = apis.SandboxState(s)
		}
		params.State = &states
	}
	return params
}
