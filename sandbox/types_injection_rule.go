package sandbox

import (
	"fmt"
	"strings"
	"time"

	"github.com/qiniu/go-sdk/v7/sandbox/internal/apis"
)

// ---------------------------------------------------------------------------
// SDK 自有类型 — 注入配置（含注入规则）
// ---------------------------------------------------------------------------

// OpenAIInjection OpenAI 兼容 API 注入配置。自动设置 Authorization: Bearer 头。
// 默认 host: api.openai.com
type OpenAIInjection struct {
	// APIKey API 密钥，可选。
	APIKey *string

	// BaseURL 可选 base URL，未指定时使用 api.openai.com。host 精确匹配；
	// path 存在时精确匹配规范化路径，尾部 * 表示前缀匹配。
	BaseURL *string

	// IfHeaders 可选请求 Header 匹配条件，满足后才注入。
	IfHeaders *map[string]string

	// IfQueries 可选请求 query 匹配条件，满足后才注入。
	IfQueries *map[string]string
}

// AnthropicInjection Anthropic API 注入配置。自动设置 x-api-key 头。
// 默认 host: api.anthropic.com
type AnthropicInjection struct {
	// APIKey API 密钥，可选。
	APIKey *string

	// BaseURL 可选 base URL，未指定时使用 api.anthropic.com。host 精确匹配；
	// path 存在时精确匹配规范化路径，尾部 * 表示前缀匹配。
	BaseURL *string

	// IfHeaders 可选请求 Header 匹配条件，满足后才注入。
	IfHeaders *map[string]string

	// IfQueries 可选请求 query 匹配条件，满足后才注入。
	IfQueries *map[string]string
}

// GeminiInjection Google Gemini API 注入配置。自动设置 x-goog-api-key 头。
// 默认 host: generativelanguage.googleapis.com
type GeminiInjection struct {
	// APIKey API 密钥，可选。
	APIKey *string

	// BaseURL 可选 base URL，未指定时使用 generativelanguage.googleapis.com。
	// host 精确匹配；path 存在时精确匹配规范化路径，尾部 * 表示前缀匹配。
	BaseURL *string

	// IfHeaders 可选请求 Header 匹配条件，满足后才注入。
	IfHeaders *map[string]string

	// IfQueries 可选请求 query 匹配条件，满足后才注入。
	IfQueries *map[string]string
}

// QiniuInjection 七牛 AI API 注入配置。七牛网关同时兼容 OpenAI 和 Anthropic 协议，
// api_key 会注入到请求实际携带的认证头（Authorization 或 x-api-key）。
// 默认 host: api.qnaigc.com
type QiniuInjection struct {
	// APIKey API 密钥。
	APIKey *string

	// BaseURL 可选 base URL，未指定时使用 api.qnaigc.com。host 精确匹配；
	// path 存在时精确匹配规范化路径，尾部 * 表示前缀匹配。
	BaseURL *string

	// IfHeaders 可选请求 Header 匹配条件，满足后才注入。
	IfHeaders *map[string]string

	// IfQueries 可选请求 query 匹配条件，满足后才注入。
	IfQueries *map[string]string
}

// GithubInjection GitHub 凭证注入。平台用此凭证克隆并校验仓库，且在沙箱运行期间为
// 匹配 github.com / api.github.com 的 HTTPS 请求自动注入认证；token 不会以明文形式
// 暴露到沙箱内。
type GithubInjection struct {
	// BaseURL 可选 base URL，未指定时平台会匹配 github.com 和 api.github.com。
	// 指定时 host 必须为 github.com 或 api.github.com。
	BaseURL *string

	// IfHeaders 可选请求 Header 匹配条件，满足后才注入。
	IfHeaders *map[string]string

	// IfQueries 可选请求 query 匹配条件，满足后才注入。
	IfQueries *map[string]string

	// Token GitHub token，对所有请求的仓库具备访问权限。
	Token *string
}

// HTTPInjection 自定义 HTTP 注入配置。IfHeaders、IfQueries 和 IfBody 只是请求匹配条件，不是授权边界；
// 沙箱进程可以构造满足条件的请求。需要限制密钥发送目标时，应严格限定 BaseURL。
type HTTPInjection struct {
	// BaseURL 匹配 HTTPS 请求的 base URL。host 精确匹配；path 存在时精确匹配
	// 规范化路径，尾部 * 表示前缀匹配。若未指定 scheme 默认为 https。
	BaseURL string

	// Headers 需要注入或覆盖的 HTTP Headers，可选。
	Headers *map[string]string

	// IfHeaders 可选请求 Header 匹配条件，满足后才注入。
	IfHeaders *map[string]string

	// IfQueries 可选请求 query 匹配条件，满足后才注入。
	IfQueries *map[string]string

	// IfBody 顶层 JSON 字符串字段的精确匹配条件，各条件必须全部满足。
	// 需要处理 body 时，非法或不支持的请求体会导致请求报错，而非视为条件不匹配。
	IfBody *map[string]string

	// Body 要覆盖或新增的顶层 JSON 字符串字段；响应不会返回这些密钥值。
	// 仅支持未压缩、最大 1 MiB 的 application/json 请求；非法或不支持的请求体会导致请求报错。
	Body *map[string]string
}

// InjectionSpec 注入配置（discriminated union），各字段互斥，只能设置一个。
type InjectionSpec struct {
	// OpenAI OpenAI 兼容 API 注入。
	OpenAI *OpenAIInjection

	// Anthropic Anthropic API 注入。
	Anthropic *AnthropicInjection

	// Gemini Google Gemini API 注入。
	Gemini *GeminiInjection

	// Qiniu 七牛 AI API 注入。
	Qiniu *QiniuInjection

	// Github GitHub 凭证注入。
	Github *GithubInjection

	// HTTP 自定义 HTTP 注入。
	HTTP *HTTPInjection
}

// VariableInjection 为指定沙箱配置环境变量注入。
// 沙箱中的环境变量包含占位符，出站 HTTPS 代理仅向 AllowedHosts 中的确切域名发送真实值。
type VariableInjection struct {
	// SecretName 是创建沙箱时设置的环境变量名，也是更新配置时的标识。
	SecretName string
	// SecretValue 是由代理替换的真实值。
	SecretValue string
	// AllowedHosts 是允许接收真实值的域名列表，仅支持确切域名。
	AllowedHosts []string
	// InjectionLocation 为 nil 时，仅替换请求头中的占位符。显式配置时按两个开关的实际值替换。
	InjectionLocation *VariableInjectionLocation
}

// VariableInjectionLocation 指定替换占位符的位置。
// 显式配置时至少一个字段为 true。仅设置 Body=true 时只替换请求体，同时替换时也要设置 Header=true。
type VariableInjectionLocation struct {
	// Header 控制是否替换请求头值中的占位符。
	Header bool
	// Body 控制是否替换请求体中的占位符。需要扫描的请求体须未压缩且不超过 1 MiB。
	Body bool
}

// MaskedVariableInjection 是环境变量注入的查询结果。
// 服务端仅返回变量名、允许的域名和替换位置。
type MaskedVariableInjection struct {
	SecretName        string
	AllowedHosts      []string
	InjectionLocation *VariableInjectionLocation
}

// SandboxInjectionSpec 沙箱注入配置（discriminated union）。
// 可引用已保存的注入规则 ID，或直接指定注入配置，各字段互斥。
type SandboxInjectionSpec struct {
	// ByID 引用已保存的注入规则 ID。
	ByID *string

	// OpenAI OpenAI 兼容 API 注入。
	OpenAI *OpenAIInjection

	// Anthropic Anthropic API 注入。
	Anthropic *AnthropicInjection

	// Gemini Google Gemini API 注入。
	Gemini *GeminiInjection

	// Qiniu 七牛 AI API 注入。
	Qiniu *QiniuInjection

	// Github GitHub 凭证注入。
	Github *GithubInjection

	// HTTP 自定义 HTTP 注入。
	HTTP *HTTPInjection

	// EnvironmentVariable 通过沙箱环境变量中的占位符注入出站 HTTPS 请求。
	EnvironmentVariable *VariableInjection
}

// MaskedSandboxInjection 沙箱当前的请求注入配置查询结果。
// APIKey、Token 和 Headers 等敏感字段仅包含服务端返回的脱敏值。
// 该类型与可写的 SandboxInjectionSpec 保持分离，不能直接用于更新配置。
type MaskedSandboxInjection struct {
	// ByID 引用的已保存注入规则 ID。
	ByID *string

	// OpenAI 已脱敏的 OpenAI 兼容 API 注入配置。
	OpenAI *OpenAIInjection

	// Anthropic 已脱敏的 Anthropic API 注入配置。
	Anthropic *AnthropicInjection

	// Gemini 已脱敏的 Google Gemini API 注入配置。
	Gemini *GeminiInjection

	// Qiniu 已脱敏的七牛 AI API 注入配置。
	Qiniu *QiniuInjection

	// Github 已脱敏的 GitHub 凭证注入配置。
	Github *GithubInjection

	// HTTP 已脱敏的自定义 HTTP 注入配置。
	HTTP *HTTPInjection

	// EnvironmentVariable 当前环境变量注入的配置元数据。
	EnvironmentVariable *MaskedVariableInjection
}

// InjectionRule 预定义的请求注入规则。
type InjectionRule struct {
	// RuleID 规则唯一标识。
	RuleID string

	// Name 规则名称，同一用户下唯一。
	Name string

	// Injection 注入配置。
	Injection InjectionSpec

	// CreatedAt 创建时间。
	CreatedAt time.Time

	// UpdatedAt 最后更新时间。
	UpdatedAt time.Time
}

// CreateInjectionRuleParams 创建注入规则的请求参数。
type CreateInjectionRuleParams struct {
	// Name 规则名称（必填），同一用户下唯一。
	Name string

	// Injection 注入配置（必填）。
	Injection InjectionSpec
}

func (p *CreateInjectionRuleParams) toAPI() (apis.PostInjectionRulesJSONRequestBody, error) {
	inj, err := injectionSpecToAPI(p.Injection)
	if err != nil {
		return apis.PostInjectionRulesJSONRequestBody{}, err
	}
	return apis.PostInjectionRulesJSONRequestBody{
		Name:      p.Name,
		Injection: inj,
	}, nil
}

// UpdateInjectionRuleParams 更新注入规则的请求参数。
type UpdateInjectionRuleParams struct {
	// Name 规则名称，可选。
	Name *string

	// Injection 注入配置，可选。
	Injection *InjectionSpec
}

func (p *UpdateInjectionRuleParams) toAPI() (apis.PutInjectionRulesRuleIDJSONRequestBody, error) {
	body := apis.PutInjectionRulesRuleIDJSONRequestBody{
		Name: p.Name,
	}
	if p.Injection != nil {
		inj, err := injectionSpecToAPI(*p.Injection)
		if err != nil {
			return body, err
		}
		body.Injection = &inj
	}
	return body, nil
}

// ---------------------------------------------------------------------------
// 转换函数 — SDK → apis
// ---------------------------------------------------------------------------

func injectionSpecToAPI(spec InjectionSpec) (apis.Injection, error) {
	count := 0
	if spec.OpenAI != nil {
		count++
	}
	if spec.Anthropic != nil {
		count++
	}
	if spec.Gemini != nil {
		count++
	}
	if spec.HTTP != nil {
		count++
	}
	if spec.Qiniu != nil {
		count++
	}
	if spec.Github != nil {
		count++
	}
	if count == 0 {
		return apis.Injection{}, fmt.Errorf("InjectionSpec: exactly one injection type must be set (OpenAI, Anthropic, Gemini, Qiniu, GitHub, or HTTP), got none")
	}
	if count > 1 {
		return apis.Injection{}, fmt.Errorf("InjectionSpec: exactly one injection type must be set, but got %d", count)
	}

	var inj apis.Injection
	var err error
	switch {
	case spec.OpenAI != nil:
		err = inj.FromOpenaiInjection(apis.OpenaiInjection{
			APIKey:    spec.OpenAI.APIKey,
			BaseURL:   spec.OpenAI.BaseURL,
			IfHeaders: spec.OpenAI.IfHeaders,
			IfQueries: spec.OpenAI.IfQueries,
			Type:      apis.Openai,
		})
	case spec.Anthropic != nil:
		err = inj.FromAnthropicInjection(apis.AnthropicInjection{
			APIKey:    spec.Anthropic.APIKey,
			BaseURL:   spec.Anthropic.BaseURL,
			IfHeaders: spec.Anthropic.IfHeaders,
			IfQueries: spec.Anthropic.IfQueries,
			Type:      apis.Anthropic,
		})
	case spec.Gemini != nil:
		err = inj.FromGeminiInjection(apis.GeminiInjection{
			APIKey:    spec.Gemini.APIKey,
			BaseURL:   spec.Gemini.BaseURL,
			IfHeaders: spec.Gemini.IfHeaders,
			IfQueries: spec.Gemini.IfQueries,
			Type:      apis.Gemini,
		})
	case spec.Qiniu != nil:
		err = inj.FromQiniuInjection(apis.QiniuInjection{
			APIKey:    spec.Qiniu.APIKey,
			BaseURL:   spec.Qiniu.BaseURL,
			IfHeaders: spec.Qiniu.IfHeaders,
			IfQueries: spec.Qiniu.IfQueries,
			Type:      apis.Qiniu,
		})
	case spec.Github != nil:
		err = inj.FromGithubInjection(apis.GithubInjection{
			BaseURL:   spec.Github.BaseURL,
			IfHeaders: spec.Github.IfHeaders,
			IfQueries: spec.Github.IfQueries,
			Token:     spec.Github.Token,
			Type:      apis.Github,
		})
	case spec.HTTP != nil:
		err = inj.FromHTTPInjection(apis.HTTPInjection{
			BaseURL:   spec.HTTP.BaseURL,
			Headers:   spec.HTTP.Headers,
			IfHeaders: spec.HTTP.IfHeaders,
			IfQueries: spec.HTTP.IfQueries,
			IfBody:    spec.HTTP.IfBody,
			Body:      spec.HTTP.Body,
			Type:      apis.HTTP,
		})
	}
	return inj, err
}

func sandboxInjectionSpecToAPI(spec SandboxInjectionSpec) (apis.SandboxInjection, error) {
	count := 0
	if spec.ByID != nil {
		count++
	}
	if spec.OpenAI != nil {
		count++
	}
	if spec.Anthropic != nil {
		count++
	}
	if spec.Gemini != nil {
		count++
	}
	if spec.Qiniu != nil {
		count++
	}
	if spec.Github != nil {
		count++
	}
	if spec.HTTP != nil {
		count++
	}
	if spec.EnvironmentVariable != nil {
		count++
	}
	if count == 0 {
		return apis.SandboxInjection{}, fmt.Errorf("SandboxInjectionSpec: exactly one injection type must be set, got none")
	}
	if count > 1 {
		return apis.SandboxInjection{}, fmt.Errorf("SandboxInjectionSpec: exactly one injection type must be set, but got %d", count)
	}

	var si apis.SandboxInjection
	var err error
	switch {
	case spec.ByID != nil:
		err = si.FromInjectionByID(apis.InjectionByID{
			ID:   *spec.ByID,
			Type: apis.ID,
		})
	case spec.OpenAI != nil:
		err = si.FromOpenaiInjection(apis.OpenaiInjection{
			APIKey:    spec.OpenAI.APIKey,
			BaseURL:   spec.OpenAI.BaseURL,
			IfHeaders: spec.OpenAI.IfHeaders,
			IfQueries: spec.OpenAI.IfQueries,
			Type:      apis.Openai,
		})
	case spec.Anthropic != nil:
		err = si.FromAnthropicInjection(apis.AnthropicInjection{
			APIKey:    spec.Anthropic.APIKey,
			BaseURL:   spec.Anthropic.BaseURL,
			IfHeaders: spec.Anthropic.IfHeaders,
			IfQueries: spec.Anthropic.IfQueries,
			Type:      apis.Anthropic,
		})
	case spec.Gemini != nil:
		err = si.FromGeminiInjection(apis.GeminiInjection{
			APIKey:    spec.Gemini.APIKey,
			BaseURL:   spec.Gemini.BaseURL,
			IfHeaders: spec.Gemini.IfHeaders,
			IfQueries: spec.Gemini.IfQueries,
			Type:      apis.Gemini,
		})
	case spec.Qiniu != nil:
		err = si.FromQiniuInjection(apis.QiniuInjection{
			APIKey:    spec.Qiniu.APIKey,
			BaseURL:   spec.Qiniu.BaseURL,
			IfHeaders: spec.Qiniu.IfHeaders,
			IfQueries: spec.Qiniu.IfQueries,
			Type:      apis.Qiniu,
		})
	case spec.Github != nil:
		err = si.FromGithubInjection(apis.GithubInjection{
			BaseURL:   spec.Github.BaseURL,
			IfHeaders: spec.Github.IfHeaders,
			IfQueries: spec.Github.IfQueries,
			Token:     spec.Github.Token,
			Type:      apis.Github,
		})
	case spec.HTTP != nil:
		err = si.FromHTTPInjection(apis.HTTPInjection{
			BaseURL:   spec.HTTP.BaseURL,
			Headers:   spec.HTTP.Headers,
			IfHeaders: spec.HTTP.IfHeaders,
			IfQueries: spec.HTTP.IfQueries,
			IfBody:    spec.HTTP.IfBody,
			Body:      spec.HTTP.Body,
			Type:      apis.HTTP,
		})
	case spec.EnvironmentVariable != nil:
		v := spec.EnvironmentVariable
		if v.SecretName == "" || v.SecretValue == "" {
			return apis.SandboxInjection{}, fmt.Errorf("environment variable injection requires SecretName and SecretValue")
		}
		if len(v.AllowedHosts) == 0 {
			return apis.SandboxInjection{}, fmt.Errorf("environment variable injection requires at least one AllowedHosts entry")
		}
		for _, host := range v.AllowedHosts {
			if host == "" || strings.ContainsAny(host, ":/*") {
				return apis.SandboxInjection{}, fmt.Errorf("environment variable injection AllowedHosts must contain exact domain names without schemes, ports, paths or wildcards")
			}
		}
		injection := apis.VariableInjection{
			AllowedHosts: v.AllowedHosts,
			SecretName:   v.SecretName,
			SecretValue:  &v.SecretValue,
			Type:         apis.EnvironmentVariable,
		}
		if location := v.InjectionLocation; location != nil {
			if !location.Header && !location.Body {
				return apis.SandboxInjection{}, fmt.Errorf("environment variable injection InjectionLocation requires Header or Body to be true")
			}
			injection.InjectionLocation = &apis.VariableInjectionLocation{Header: &location.Header, Body: &location.Body}
		}
		err = si.FromVariableInjection(injection)
	}
	return si, err
}

// ---------------------------------------------------------------------------
// 转换函数 — apis → SDK
// ---------------------------------------------------------------------------

func injectionSpecFromAPI(inj apis.Injection) (InjectionSpec, error) {
	disc, err := inj.Discriminator()
	if err != nil {
		return InjectionSpec{}, err
	}
	switch disc {
	case string(apis.Openai):
		v, err := inj.AsOpenaiInjection()
		if err != nil {
			return InjectionSpec{}, err
		}
		return InjectionSpec{OpenAI: &OpenAIInjection{APIKey: v.APIKey, BaseURL: v.BaseURL, IfHeaders: v.IfHeaders, IfQueries: v.IfQueries}}, nil
	case string(apis.Anthropic):
		v, err := inj.AsAnthropicInjection()
		if err != nil {
			return InjectionSpec{}, err
		}
		return InjectionSpec{Anthropic: &AnthropicInjection{APIKey: v.APIKey, BaseURL: v.BaseURL, IfHeaders: v.IfHeaders, IfQueries: v.IfQueries}}, nil
	case string(apis.Gemini):
		v, err := inj.AsGeminiInjection()
		if err != nil {
			return InjectionSpec{}, err
		}
		return InjectionSpec{Gemini: &GeminiInjection{APIKey: v.APIKey, BaseURL: v.BaseURL, IfHeaders: v.IfHeaders, IfQueries: v.IfQueries}}, nil
	case string(apis.Qiniu):
		v, err := inj.AsQiniuInjection()
		if err != nil {
			return InjectionSpec{}, err
		}
		return InjectionSpec{Qiniu: &QiniuInjection{APIKey: v.APIKey, BaseURL: v.BaseURL, IfHeaders: v.IfHeaders, IfQueries: v.IfQueries}}, nil
	case string(apis.Github):
		v, err := inj.AsGithubInjection()
		if err != nil {
			return InjectionSpec{}, err
		}
		return InjectionSpec{Github: &GithubInjection{BaseURL: v.BaseURL, IfHeaders: v.IfHeaders, IfQueries: v.IfQueries, Token: v.Token}}, nil
	case string(apis.HTTP):
		v, err := inj.AsHTTPInjection()
		if err != nil {
			return InjectionSpec{}, err
		}
		return InjectionSpec{HTTP: &HTTPInjection{BaseURL: v.BaseURL, Headers: v.Headers, IfHeaders: v.IfHeaders, IfQueries: v.IfQueries, IfBody: v.IfBody}}, nil
	default:
		return InjectionSpec{}, fmt.Errorf("unknown injection type: %s", disc)
	}
}

func maskedSandboxInjectionFromAPI(inj apis.SandboxInjection) (MaskedSandboxInjection, error) {
	disc, err := inj.Discriminator()
	if err != nil {
		return MaskedSandboxInjection{}, err
	}
	switch disc {
	case string(apis.ID):
		v, err := inj.AsInjectionByID()
		if err != nil {
			return MaskedSandboxInjection{}, err
		}
		return MaskedSandboxInjection{ByID: &v.ID}, nil
	case string(apis.Openai):
		v, err := inj.AsOpenaiInjection()
		if err != nil {
			return MaskedSandboxInjection{}, err
		}
		return MaskedSandboxInjection{OpenAI: &OpenAIInjection{APIKey: v.APIKey, BaseURL: v.BaseURL, IfHeaders: v.IfHeaders, IfQueries: v.IfQueries}}, nil
	case string(apis.Anthropic):
		v, err := inj.AsAnthropicInjection()
		if err != nil {
			return MaskedSandboxInjection{}, err
		}
		return MaskedSandboxInjection{Anthropic: &AnthropicInjection{APIKey: v.APIKey, BaseURL: v.BaseURL, IfHeaders: v.IfHeaders, IfQueries: v.IfQueries}}, nil
	case string(apis.Gemini):
		v, err := inj.AsGeminiInjection()
		if err != nil {
			return MaskedSandboxInjection{}, err
		}
		return MaskedSandboxInjection{Gemini: &GeminiInjection{APIKey: v.APIKey, BaseURL: v.BaseURL, IfHeaders: v.IfHeaders, IfQueries: v.IfQueries}}, nil
	case string(apis.Qiniu):
		v, err := inj.AsQiniuInjection()
		if err != nil {
			return MaskedSandboxInjection{}, err
		}
		return MaskedSandboxInjection{Qiniu: &QiniuInjection{APIKey: v.APIKey, BaseURL: v.BaseURL, IfHeaders: v.IfHeaders, IfQueries: v.IfQueries}}, nil
	case string(apis.Github):
		v, err := inj.AsGithubInjection()
		if err != nil {
			return MaskedSandboxInjection{}, err
		}
		return MaskedSandboxInjection{Github: &GithubInjection{BaseURL: v.BaseURL, IfHeaders: v.IfHeaders, IfQueries: v.IfQueries, Token: v.Token}}, nil
	case string(apis.HTTP):
		v, err := inj.AsHTTPInjection()
		if err != nil {
			return MaskedSandboxInjection{}, err
		}
		return MaskedSandboxInjection{HTTP: &HTTPInjection{BaseURL: v.BaseURL, Headers: v.Headers, IfHeaders: v.IfHeaders, IfQueries: v.IfQueries, IfBody: v.IfBody}}, nil
	case string(apis.EnvironmentVariable):
		v, err := inj.AsVariableInjection()
		if err != nil {
			return MaskedSandboxInjection{}, err
		}
		injection := &MaskedVariableInjection{SecretName: v.SecretName, AllowedHosts: v.AllowedHosts}
		if location := v.InjectionLocation; location != nil {
			injection.InjectionLocation = &VariableInjectionLocation{
				Header: location.Header != nil && *location.Header,
				Body:   location.Body != nil && *location.Body,
			}
		}
		return MaskedSandboxInjection{EnvironmentVariable: injection}, nil
	default:
		return MaskedSandboxInjection{}, fmt.Errorf("unknown sandbox injection type: %s", disc)
	}
}

func maskedSandboxInjectionsFromAPI(injections []apis.SandboxInjection) ([]MaskedSandboxInjection, error) {
	if injections == nil {
		return nil, nil
	}
	result := make([]MaskedSandboxInjection, len(injections))
	for i, injection := range injections {
		spec, err := maskedSandboxInjectionFromAPI(injection)
		if err != nil {
			return nil, err
		}
		result[i] = spec
	}
	return result, nil
}

func injectionRuleFromAPI(a apis.InjectionRule) (InjectionRule, error) {
	spec, err := injectionSpecFromAPI(a.Injection)
	if err != nil {
		return InjectionRule{}, err
	}
	return InjectionRule{
		RuleID:    a.RuleID,
		Name:      a.Name,
		Injection: spec,
		CreatedAt: a.CreatedAt,
		UpdatedAt: a.UpdatedAt,
	}, nil
}

func injectionRulesFromAPI(a []apis.InjectionRule) ([]InjectionRule, error) {
	if a == nil {
		return nil, nil
	}
	result := make([]InjectionRule, len(a))
	for i, r := range a {
		rule, err := injectionRuleFromAPI(r)
		if err != nil {
			return nil, err
		}
		result[i] = rule
	}
	return result, nil
}
