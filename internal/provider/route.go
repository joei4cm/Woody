package provider

import (
	"errors"
	"fmt"
	"math"
	"net"
	"net/url"
	"os"
	"regexp"
	"strconv"
	"strings"
)

const (
	Messages  = "messages"
	Chat      = "chat"
	Responses = "responses"
	Gemini    = "gemini"
)

// A route is a member's independent connection. Only a credential reference
// is persisted. Custom hosts never inherit an unrelated provider's secret.
type Route struct {
	Engine      string  `json:"engine,omitempty"`
	Window      int     `json:"-"` // Explicit runtime override for this request only.
	Protocol    string  `json:"protocol,omitempty"`
	Base        string  `json:"base_url,omitempty"`
	KeyEnv      string  `json:"key_env,omitempty"`
	MaxOutput   int     `json:"max_output,omitempty"`
	Context     int     `json:"-"` // resolved on the host, never a user setting
	InputRate   float64 `json:"input_rate,omitempty"`
	OutputRate  float64 `json:"output_rate,omitempty"`
	Reasoning   string  `json:"reasoning,omitempty"`
	Temperature string  `json:"temperature,omitempty"`
	NoStream    bool    `json:"no_stream,omitempty"`
	Edit        bool    `json:"edit,omitempty"`
}

func Preset(id string) Route {
	switch id {
	case "", "anthropic":
		return Route{Protocol: Messages, Base: "https://api.anthropic.com/v1", KeyEnv: "ANTHROPIC_API_KEY"}
	case "openai":
		return Route{Protocol: Responses, Base: "https://api.openai.com/v1", KeyEnv: "OPENAI_API_KEY"}
	case "google", "gemini":
		return Route{Protocol: Gemini, Base: "https://generativelanguage.googleapis.com/v1beta", KeyEnv: "GEMINI_API_KEY"}
	case "xai":
		return Route{Protocol: Chat, Base: "https://api.x.ai/v1", KeyEnv: "XAI_API_KEY"}
	case "minimax":
		return Route{Protocol: Messages, Base: "https://api.minimax.io/anthropic/v1", KeyEnv: "MINIMAX_API_KEY"}
	case "kimi":
		return Route{Protocol: Messages, Base: "https://api.kimi.com/coding/v1", KeyEnv: "KIMI_API_KEY"}
	case "zai":
		return Route{Protocol: Chat, Base: "https://api.z.ai/api/coding/paas/v4", KeyEnv: "ZAI_API_KEY"}
	case "deepseek":
		return Route{Protocol: Chat, Base: "https://api.deepseek.com/v1", KeyEnv: "DEEPSEEK_API_KEY"}
	case "openrouter":
		return Route{Protocol: Chat, Base: "https://openrouter.ai/api/v1", KeyEnv: "OPENROUTER_API_KEY"}
	case "ollama":
		return Route{Protocol: Chat, Base: "http://127.0.0.1:11434/v1"}
	case "lmstudio":
		return Route{Protocol: Chat, Base: "http://127.0.0.1:1234/v1"}
	default:
		return Route{Protocol: Chat}
	}
}
func (a ConfiguredAgent) Connection() Route {
	r := a.Route
	p := Preset(a.ProviderID)
	if r.Protocol == "" {
		r.Protocol = p.Protocol
	}
	if r.Base == "" && p.Base != "" {
		r.Base = p.Base
		if r.KeyEnv == "" {
			r.KeyEnv = p.KeyEnv
		}
		if a.ProviderID == "" || a.ProviderID == "anthropic" {
			if env := os.Getenv("ANTHROPIC_BASE_URL"); env != "" {
				r.Base = env
			}
			if a.Route.KeyEnv == "" && os.Getenv("ANTHROPIC_AUTH_TOKEN") != "" {
				r.KeyEnv = "ANTHROPIC_AUTH_TOKEN"
			}
		}
	}
	r.Base = strings.TrimRight(strings.TrimSpace(r.Base), "/")
	if r.MaxOutput == 0 {
		r.MaxOutput = 4096
		if r.Context > 0 && r.Context <= r.MaxOutput {
			// Leave input space on small local windows. Explicit limits are validated below.
			r.MaxOutput = max(1, r.Context/4)
		}
	}
	if r.Context == 0 {
		r.Context = 32768
	}
	return r
}

var keyName = regexp.MustCompile("^[A-Z_][A-Z0-9_]*(KEY|TOKEN|SECRET)(_[0-9]+)?$")

func (r Route) Validate() error {
	switch r.Protocol {
	case Messages, Chat, Responses, Gemini:
	default:
		return errors.New("请选择接口协议")
	}
	if r.Engine != "" && (r.Engine != "pi" || r.Temperature != "" || r.Reasoning == "max" || r.Window != 0) {
		return errors.New("请检查接入设置")
	}
	if r.Reasoning != "" && !(r.Engine == "pi" && (r.Reasoning == "off" || r.Reasoning == "minimal")) && r.Reasoning != "low" && r.Reasoning != "medium" && r.Reasoning != "high" && r.Reasoning != "xhigh" && r.Reasoning != "max" {
		return errors.New("请检查接入设置")
	}
	if r.Temperature != "" {
		t, err := strconv.ParseFloat(r.Temperature, 64)
		if err != nil || math.IsNaN(t) || t < 0 || t > 1 || r.Reasoning != "" {
			return errors.New("温度须在 0 到 1 之间，请关闭推理强度")
		}
	}
	u, err := url.Parse(r.Base)
	if err != nil || u.Hostname() == "" || u.User != nil || u.RawQuery != "" || u.Fragment != "" || u.ForceQuery || strings.Contains(r.Base, "sk-") {
		return errors.New("请填写不含凭据、查询参数和片段的接口地址")
	}
	local := u.Hostname() == "localhost" || net.ParseIP(u.Hostname()).IsLoopback()
	if u.Scheme != "https" && !(local && u.Scheme == "http") {
		return errors.New("远程接口需要 HTTPS，本机支持 HTTP")
	}
	if r.KeyEnv == "" && !local {
		return errors.New("请指定密钥环境变量")
	}
	if r.KeyEnv != "" && !keyName.MatchString(r.KeyEnv) {
		return errors.New("这里只填写环境变量名，例如 TEAM_API_KEY，不能粘贴密钥")
	}
	if r.MaxOutput < 1 || r.Context <= r.MaxOutput || r.InputRate < 0 || r.OutputRate < 0 {
		return errors.New("请检查单价与长度，输出上限应小于上下文窗口")
	}
	return nil
}
func (a ConfiguredAgent) Ready() error {
	if strings.TrimSpace(a.ModelID) == "" {
		return errors.New("请填写模型 ID")
	}
	r := a.Connection()
	if err := r.Validate(); err != nil {
		return err
	}
	if r.KeyEnv != "" && os.Getenv(r.KeyEnv) == "" {
		return fmt.Errorf("缺少环境变量 %s", r.KeyEnv)
	}
	return nil
}
