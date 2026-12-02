package httpapi

import "strings"

// aiProviderSpec is the public provider catalog used by the administration
// console and by endpoint/protocol resolution in the AI client.
type aiProviderSpec struct {
	Code        string   `json:"code"`
	Name        string   `json:"name"`
	Short       string   `json:"short"`
	Protocol    string   `json:"-"`
	Endpoint    string   `json:"endpoint"`
	KeyPrefix   string   `json:"keyPrefix"`
	KeyHint     string   `json:"keyHint"`
	Color       string   `json:"color"`
	Models      []string `json:"models"`
	DocsURL     string   `json:"docsUrl,omitempty"`
	CustomLabel bool     `json:"customLabel,omitempty"`
}

var aiProviderCatalog = []aiProviderSpec{
	{
		Code: "openai", Name: "OpenAI", Short: "OpenAI", Protocol: "openai",
		Endpoint: "https://api.openai.com/v1", KeyPrefix: "sk-",
		KeyHint: "OpenAI API keys start with sk-", Color: "#10a37f",
		Models: []string{"gpt-5.2", "gpt-5.2-mini", "gpt-4.1", "gpt-4.1-mini", "o4-mini"},
	},
	{
		Code: "anthropic", Name: "Anthropic Claude", Short: "Claude", Protocol: "anthropic",
		Endpoint: "https://api.anthropic.com", KeyPrefix: "sk-ant-",
		KeyHint: "Anthropic API keys start with sk-ant-", Color: "#d97757",
		Models: []string{"claude-opus-5-5", "claude-sonnet-5-5", "claude-haiku-5-5"},
	},
	{
		Code: "google", Name: "Google Gemini", Short: "Gemini", Protocol: "google",
		Endpoint: "https://generativelanguage.googleapis.com", KeyPrefix: "AIza",
		KeyHint: "Google AI Studio keys usually start with AIza", Color: "#4285f4",
		Models: []string{"gemini-3-pro", "gemini-3-flash", "gemini-2.5-pro", "gemini-2.5-flash"},
	},
	{
		Code: "azure", Name: "Azure OpenAI", Short: "Azure", Protocol: "azure",
		Endpoint:  "https://YOUR-RESOURCE.openai.azure.com/openai/deployments/YOUR-DEPLOYMENT",
		KeyPrefix: "", KeyHint: "Use the key from your Azure OpenAI resource", Color: "#0078d4",
		Models: []string{"gpt-5.2", "gpt-4.1", "gpt-4.1-mini"},
	},
	{
		Code: "deepseek", Name: "DeepSeek", Short: "DeepSeek", Protocol: "openai",
		Endpoint: "https://api.deepseek.com/v1", KeyPrefix: "sk-",
		KeyHint: "DeepSeek API keys start with sk-", Color: "#4d6bfe",
		Models: []string{"deepseek-chat", "deepseek-reasoner"},
	},
	{
		Code: "mistral", Name: "Mistral AI", Short: "Mistral", Protocol: "openai",
		Endpoint: "https://api.mistral.ai/v1", KeyPrefix: "",
		KeyHint: "Paste the API key from your Mistral workspace", Color: "#f97316",
		Models: []string{"mistral-large-latest", "mistral-medium-latest", "codestral-latest"},
	},
	{
		Code: "groq", Name: "Groq", Short: "Groq", Protocol: "openai",
		Endpoint: "https://api.groq.com/openai/v1", KeyPrefix: "gsk_",
		KeyHint: "Groq API keys start with gsk_", Color: "#f55036",
		Models: []string{"llama-3.3-70b-versatile", "llama-3.1-8b-instant", "openai/gpt-oss-120b"},
	},
	{
		Code: "together", Name: "Together AI", Short: "Together", Protocol: "openai",
		Endpoint: "https://api.together.xyz/v1", KeyPrefix: "",
		KeyHint: "Paste the API key from your Together account", Color: "#0f766e",
		Models: []string{"meta-llama/Llama-4-Maverick-17B-128E-Instruct-Turbo", "Qwen/Qwen3-235B-A22B-Instruct-2507", "deepseek-ai/DeepSeek-V3"},
	},
	{
		Code: "xai", Name: "xAI Grok", Short: "xAI", Protocol: "openai",
		Endpoint: "https://api.x.ai/v1", KeyPrefix: "xai-",
		KeyHint: "xAI API keys start with xai-", Color: "#111827",
		Models: []string{"grok-4", "grok-3", "grok-3-mini"},
	},
	{
		Code: "openrouter", Name: "OpenRouter", Short: "OpenRouter", Protocol: "openai",
		Endpoint: "https://openrouter.ai/api/v1", KeyPrefix: "sk-or-",
		KeyHint: "OpenRouter keys start with sk-or-", Color: "#7c3aed",
		Models: []string{"openai/gpt-5.2", "anthropic/claude-sonnet-5-5", "google/gemini-3-pro", "deepseek/deepseek-chat"},
	},
	{
		Code: "custom", Name: "Other provider", Short: "Other", Protocol: "openai",
		Endpoint: "", KeyPrefix: "", KeyHint: "Enter the key prefix expected by your provider",
		Color: "#5b6978", Models: []string{}, CustomLabel: true,
	},
}

func aiProviderSpecFor(code string) (aiProviderSpec, bool) {
	code = strings.ToLower(strings.TrimSpace(code))
	for _, provider := range aiProviderCatalog {
		if provider.Code == code {
			return provider, true
		}
	}
	return aiProviderSpec{}, false
}

func aiProviderName(code, label string) string {
	label = strings.TrimSpace(label)
	if label != "" {
		return label
	}
	if provider, ok := aiProviderSpecFor(code); ok {
		return provider.Name
	}
	if code == "" {
		return "Not configured"
	}
	return code
}

func aiProviderDefaultEndpoint(code string) string {
	if provider, ok := aiProviderSpecFor(code); ok {
		return provider.Endpoint
	}
	return ""
}

func aiProviderProtocol(code string) string {
	if provider, ok := aiProviderSpecFor(code); ok {
		return provider.Protocol
	}
	return "openai"
}

func aiProviderKeyPrefix(code string) string {
	if provider, ok := aiProviderSpecFor(code); ok {
		return provider.KeyPrefix
	}
	return ""
}

func validAIProviderCode(code string) bool {
	_, ok := aiProviderSpecFor(code)
	return ok
}
