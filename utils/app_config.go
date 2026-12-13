package utils

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"time"
	"unicode"
	"unicode/utf8"

	"github.com/knadh/koanf/parsers/yaml"
	"github.com/knadh/koanf/providers/file"
	"github.com/knadh/koanf/providers/structs"
	"github.com/knadh/koanf/v2"
	"github.com/samber/lo"
)

type AttachmentConfig struct {
	UseS3     bool   `json:"useS3" yaml:"useS3"`
	Endpoint  string `json:"endpoint" yaml:"endpoint"`
	Bucket    string `json:"bucket" yaml:"bucket"`
	AccessKey string `json:"accessKey" yaml:"accessKey"`
	SecretKey string `json:"secretKey" yaml:"secretKey"`
	Token     string `json:"token" yaml:"token"`
}

type AuthConfig struct {
	FrontendSalt   string                `json:"frontendSalt" yaml:"frontendSalt"`
	PasswordHash   string                `json:"passwordHash" yaml:"passwordHash"`
	TokenSecret    string                `json:"tokenSecret" yaml:"tokenSecret"`
	SessionTTL     string                `json:"sessionTTL" yaml:"sessionTTL"`
	AccessRules    AuthAccessRulesConfig `json:"accessRules" yaml:"accessRules"`
	ProxyHeader    string                `json:"proxyHeader" yaml:"proxyHeader"`
	TrustedProxies []string              `json:"trustedProxies" yaml:"trustedProxies"`

	sessionDuration time.Duration
}

// SessionDuration parses the configured auth session TTL and falls back to 30 days on errors.
func (c *AuthConfig) SessionDuration() time.Duration {
	if c == nil {
		return 0
	}
	if c.sessionDuration != 0 {
		return c.sessionDuration
	}
	if c.SessionTTL == "" {
		c.sessionDuration = 30 * 24 * time.Hour
		return c.sessionDuration
	}
	dur, err := time.ParseDuration(c.SessionTTL)
	if err != nil {
		c.sessionDuration = 30 * 24 * time.Hour
		return c.sessionDuration
	}
	c.sessionDuration = dur
	return c.sessionDuration
}

type TerminalShellConfig struct {
	Windows string `json:"windows" yaml:"windows"`
	Linux   string `json:"linux" yaml:"linux"`
	Darwin  string `json:"darwin" yaml:"darwin"`
}

type DeveloperConfig struct {
	EnableTerminalScrollback               bool                               `json:"enableTerminalScrollback" yaml:"enableTerminalScrollback"`
	EnableTerminalStateSnapshot            bool                               `json:"enableTerminalStateSnapshot" yaml:"enableTerminalStateSnapshot"`
	WebSessionCodexClientName              string                             `json:"webSessionCodexClientName" yaml:"webSessionCodexClientName"`
	WebSessionCodexClientTitle             string                             `json:"webSessionCodexClientTitle" yaml:"webSessionCodexClientTitle"`
	WebSessionCodexClientVersion           string                             `json:"webSessionCodexClientVersion" yaml:"webSessionCodexClientVersion"`
	WebSessionCodexDefaultModel            string                             `json:"webSessionCodexDefaultModel" yaml:"webSessionCodexDefaultModel"`
	WebSessionCodexContextWindow           int64                              `json:"webSessionCodexContextWindow" yaml:"webSessionCodexContextWindow"`
	WebSessionCodexDefaultReasoningEffort  string                             `json:"webSessionCodexDefaultReasoningEffort" yaml:"webSessionCodexDefaultReasoningEffort"`
	WebSessionCodexDefaultPermissionLevel  string                             `json:"webSessionCodexDefaultPermissionLevel" yaml:"webSessionCodexDefaultPermissionLevel"`
	WebSessionCodexDefaultSyncMode         string                             `json:"webSessionCodexDefaultSyncMode" yaml:"webSessionCodexDefaultSyncMode"`
	WebSessionClaudeDefaultModel           string                             `json:"webSessionClaudeDefaultModel" yaml:"webSessionClaudeDefaultModel"`
	WebSessionClaudeDefaultReasoningEffort string                             `json:"webSessionClaudeDefaultReasoningEffort" yaml:"webSessionClaudeDefaultReasoningEffort"`
	WebSessionClaudeDefaultRuntime         string                             `json:"webSessionClaudeDefaultRuntime" yaml:"webSessionClaudeDefaultRuntime"`
	WebSessionPiDefaultModel               string                             `json:"webSessionPiDefaultModel" yaml:"webSessionPiDefaultModel"`
	WebSessionPiDefaultReasoningEffort     string                             `json:"webSessionPiDefaultReasoningEffort" yaml:"webSessionPiDefaultReasoningEffort"`
	WebSessionDevinDefaultModel            string                             `json:"webSessionDevinDefaultModel" yaml:"webSessionDevinDefaultModel"`
	WebSessionDevinDefaultReasoningEffort  string                             `json:"webSessionDevinDefaultReasoningEffort" yaml:"webSessionDevinDefaultReasoningEffort"`
	WebSessionDevinDefaultPermissionLevel  string                             `json:"webSessionDevinDefaultPermissionLevel" yaml:"webSessionDevinDefaultPermissionLevel"`
	WebSessionAgyAuthMode                  string                             `json:"webSessionAgyAuthMode" yaml:"webSessionAgyAuthMode"`
	WebSessionAgyApiKey                    string                             `json:"webSessionAgyApiKey" yaml:"webSessionAgyApiKey"`
	WebSessionAgyContextWindow             int64                              `json:"webSessionAgyContextWindow" yaml:"webSessionAgyContextWindow"`
	WebSessionAgyDefaultModel              string                             `json:"webSessionAgyDefaultModel" yaml:"webSessionAgyDefaultModel"`
	WebSessionAgyDefaultReasoningEffort    string                             `json:"webSessionAgyDefaultReasoningEffort" yaml:"webSessionAgyDefaultReasoningEffort"`
	WebSessionAgyDefaultPermissionLevel    string                             `json:"webSessionAgyDefaultPermissionLevel" yaml:"webSessionAgyDefaultPermissionLevel"`
	WebSessionAutoRetryDefaults            WebSessionAutoRetryDefaultsConfig  `json:"webSessionAutoRetryDefaults" yaml:"webSessionAutoRetryDefaults"`
	WebSessionActiveCallTimeout            WebSessionActiveCallTimeoutConfig  `json:"webSessionActiveCallTimeout" yaml:"webSessionActiveCallTimeout"`
	WebSessionPromptCacheRenewal           WebSessionPromptCacheRenewalConfig `json:"webSessionPromptCacheRenewal" yaml:"webSessionPromptCacheRenewal" required:"false"`
}

type WebSessionPromptCacheRenewalConfig struct {
	IntervalSeconds       int `json:"intervalSeconds" yaml:"intervalSeconds"`
	SampleTimeoutSeconds  int `json:"sampleTimeoutSeconds" yaml:"sampleTimeoutSeconds"`
	FailureBackoffSeconds int `json:"failureBackoffSeconds" yaml:"failureBackoffSeconds"`
}

func NormalizeWebSessionPromptCacheRenewalConfig(config WebSessionPromptCacheRenewalConfig) WebSessionPromptCacheRenewalConfig {
	if config.IntervalSeconds <= 0 || config.IntervalSeconds == 240 {
		config.IntervalSeconds = 25 * 60
	}
	if config.SampleTimeoutSeconds <= 0 {
		config.SampleTimeoutSeconds = 30
	}
	if config.FailureBackoffSeconds <= 0 {
		config.FailureBackoffSeconds = 480
	}
	config.IntervalSeconds = max(30, min(config.IntervalSeconds, 3600))
	config.SampleTimeoutSeconds = min(config.SampleTimeoutSeconds, 45)
	config.FailureBackoffSeconds = max(30, min(config.FailureBackoffSeconds, 3600))
	return config
}

type WebSessionAutoRetryDefaultsConfig struct {
	Scope                    string `json:"scope" yaml:"scope"`
	Preset                   string `json:"preset" yaml:"preset"`
	MaxAttempts              int    `json:"maxAttempts" yaml:"maxAttempts"`
	DispatchPendingOnFailure bool   `json:"dispatchPendingOnFailure" yaml:"dispatchPendingOnFailure"`
}

type SettingMode string

const (
	SettingModeDefault SettingMode = "default"
	SettingModeOn      SettingMode = "on"
	SettingModeOff     SettingMode = "off"
)

type WebSessionActiveCallTimeoutMode string

const (
	WebSessionActiveCallTimeoutModeDefault WebSessionActiveCallTimeoutMode = "default"
	WebSessionActiveCallTimeoutModeCustom  WebSessionActiveCallTimeoutMode = "custom"
)

type WebSessionActiveCallTimeoutKindsConfig struct {
	UseDefault bool `json:"useDefault" yaml:"useDefault"`
	MCP        bool `json:"mcp" yaml:"mcp"`
	Command    bool `json:"command" yaml:"command"`
	Tool       bool `json:"tool" yaml:"tool"`
}

type WebSessionActiveCallTimeoutConfig struct {
	EnabledMode          SettingMode                            `json:"enabledMode" yaml:"enabledMode"`
	TimeoutMode          WebSessionActiveCallTimeoutMode        `json:"timeoutMode" yaml:"timeoutMode"`
	CustomTimeoutSeconds int                                    `json:"customTimeoutSeconds" yaml:"customTimeoutSeconds"`
	PromptTemplate       string                                 `json:"promptTemplate" yaml:"promptTemplate"`
	CallKinds            WebSessionActiveCallTimeoutKindsConfig `json:"callKinds" yaml:"callKinds"`
}

type WebSessionQuickInputConfig struct {
	Pinned          []string            `json:"pinned" yaml:"pinned"`
	Recent          []string            `json:"recent" yaml:"recent"`
	RecentByProject map[string][]string `json:"recentByProject,omitempty" yaml:"recentByProject,omitempty"`
}

type UIConfig struct {
	PageTitle            string                     `json:"pageTitle" yaml:"pageTitle"`
	RecentProjectsLimit  int                        `json:"recentProjectsLimit" yaml:"recentProjectsLimit"`
	DailyTipEnabled      bool                       `json:"dailyTipEnabled" yaml:"dailyTipEnabled"`
	WebSessionQuickInput WebSessionQuickInputConfig `json:"webSessionQuickInput" yaml:"webSessionQuickInput"`
}

const (
	DefaultPageTitle                      = "Code Kanban"
	MaxPageTitleRunes                     = 64
	DefaultRecentProjectsLimit            = 10
	MaxRecentProjectsLimit                = 20
	WebSessionQuickInputRecentLimit       = 30
	DefaultWebSessionCodexModel           = "gpt-5.6-sol"
	DefaultWebSessionCodexClientName      = "codekanban-web-session"
	DefaultWebSessionCodexClientTitle     = "Code Kanban Web Session"
	DefaultWebSessionCodexClientVersion   = "0.0.0"
	DefaultWebSessionCodexReasoningEffort = "xhigh"
	DefaultWebSessionCodexPermissionLevel = "elevated"
	DefaultWebSessionCodexSyncMode        = "fast"
	WebSessionCodexDefaultSetting         = "default"
	WebSessionCodexModelDefaultEffort     = "model_default"
	WebSessionCodexStandardPermission     = "standard"
	DefaultWebSessionAutoRetryScope       = "network_only"
	DefaultWebSessionAutoRetryPreset      = "gentle_stop"
	DefaultWebSessionAutoRetryMaxAttempts = 0
	MaxWebSessionAutoRetryMaxAttempts     = 100
)

var defaultWebSessionAutoRetryDefaultsConfig = WebSessionAutoRetryDefaultsConfig{
	Scope:                    DefaultWebSessionAutoRetryScope,
	Preset:                   DefaultWebSessionAutoRetryPreset,
	MaxAttempts:              DefaultWebSessionAutoRetryMaxAttempts,
	DispatchPendingOnFailure: false,
}

var defaultWebSessionQuickInputConfig = WebSessionQuickInputConfig{
	Pinned:          []string{"continue"},
	Recent:          []string{},
	RecentByProject: map[string][]string{},
}

const (
	DefaultWebSessionActiveCallTimeoutSeconds = 120
	minWebSessionActiveCallTimeoutSeconds     = 10
	DefaultWebSessionActiveCallTimeoutPrompt  = "The current ${call} call has been running for ${duration} and may be stuck. It was interrupted automatically. Continue."
)

var defaultWebSessionActiveCallTimeoutCallKindsConfig = WebSessionActiveCallTimeoutKindsConfig{
	UseDefault: true,
	MCP:        true,
	Command:    false,
	Tool:       true,
}

var defaultWebSessionActiveCallTimeoutConfig = WebSessionActiveCallTimeoutConfig{
	EnabledMode:          SettingModeDefault,
	TimeoutMode:          WebSessionActiveCallTimeoutModeDefault,
	CustomTimeoutSeconds: DefaultWebSessionActiveCallTimeoutSeconds,
	PromptTemplate:       DefaultWebSessionActiveCallTimeoutPrompt,
	CallKinds:            defaultWebSessionActiveCallTimeoutCallKindsConfig,
}

// WorktreeConfig Worktree 全局配置。
type WorktreeConfig struct {
	GlobalBaseDir        string `json:"globalBaseDir" yaml:"globalBaseDir"`               // 全局 Worktree 基础目录
	GlobalDirNamePattern string `json:"globalDirNamePattern" yaml:"globalDirNamePattern"` // 全局目录命名模式（支持 {projectName}、{branch}）
}

const (
	GitEngineAuto    = "auto"
	GitEngineBuiltin = "builtin"
	GitEngineSystem  = "system"
)

type GitConfig struct {
	ReadEngine  string `json:"readEngine" yaml:"readEngine" enum:"auto,builtin,system"`
	WriteEngine string `json:"writeEngine" yaml:"writeEngine" enum:"auto,builtin,system"`
	Executable  string `json:"executable" yaml:"executable"`
}

func NormalizeGitConfig(config GitConfig) GitConfig {
	normalizeEngine := func(value string) string {
		switch strings.ToLower(strings.TrimSpace(value)) {
		case GitEngineBuiltin:
			return GitEngineBuiltin
		case GitEngineSystem:
			return GitEngineSystem
		default:
			return GitEngineAuto
		}
	}
	return GitConfig{
		ReadEngine:  normalizeEngine(config.ReadEngine),
		WriteEngine: normalizeEngine(config.WriteEngine),
		Executable:  strings.TrimSpace(config.Executable),
	}
}

type TerminalConfig struct {
	Shell                 TerminalShellConfig `json:"shell" yaml:"shell"`
	IdleTimeout           string              `json:"idleTimeout" yaml:"idleTimeout"`
	MaxSessionsPerProject int                 `json:"maxSessionsPerProject" yaml:"maxSessionsPerProject"`
	AllowedRoots          []string            `json:"allowedRoots" yaml:"allowedRoots"`
	Encoding              string              `json:"encoding" yaml:"encoding"`
	ScrollbackBytes       int                 `json:"scrollbackBytes" yaml:"scrollbackBytes"`

	idleDuration time.Duration
}

// IdleDuration parses the configured timeout string and falls back to 10 minutes on errors.
func (c *TerminalConfig) IdleDuration() time.Duration {
	if c == nil {
		return 0
	}
	if c.idleDuration != 0 {
		return c.idleDuration
	}
	if c.IdleTimeout == "" {
		c.idleDuration = 10 * time.Minute
		return c.idleDuration
	}
	dur, err := time.ParseDuration(c.IdleTimeout)
	if err != nil {
		c.idleDuration = 10 * time.Minute
		return c.idleDuration
	}
	c.idleDuration = dur
	return c.idleDuration
}

type AppConfig struct {
	ConfigStoreVersion     int              `json:"configStoreVersion,omitempty" yaml:"configStoreVersion,omitempty"`
	ServeAt                string           `json:"serveAt" yaml:"serveAt"`
	Domain                 string           `json:"domain" yaml:"domain"`
	RegisterOpen           bool             `json:"registerOpen" yaml:"registerOpen"`
	WebUrl                 string           `json:"webUrl" yaml:"webUrl"`
	AttachmentSizeLimit    int64            `json:"attachmentSizeLimit" yaml:"attachmentSizeLimit"`
	ImageCompress          bool             `json:"imageCompress" yaml:"imageCompress"`
	LogFile                string           `json:"logFile" yaml:"logFile"`
	LogLevel               string           `json:"logLevel" yaml:"logLevel"`
	DBLogLevel             int              `json:"dbLogLevel" yaml:"dbLogLevel"`
	CorsAllowOrigins       string           `json:"corsAllowOrigins" yaml:"corsAllowOrigins"`
	UIOverwrite            string           `json:"uiOverwrite" yaml:"uiOverwrite"`
	AutoMigrate            bool             `json:"autoMigrate" yaml:"autoMigrate"`
	OpenAPIEnabled         bool             `json:"openapiEnabled" yaml:"openapiEnabled"`
	DocsPath               string           `json:"docsPath" yaml:"docsPath"`
	APITitle               string           `json:"apiTitle" yaml:"apiTitle"`
	APIVersion             string           `json:"apiVersion" yaml:"apiVersion"`
	AttachmentConfig       AttachmentConfig `json:"attachmentConfig" yaml:"attachmentConfig"`
	DSN                    string           `json:"dbUrl" yaml:"dbUrl"`
	PrintConfig            bool             `json:"printConfig" yaml:"printConfig"`
	DisableAutoOpenBrowser bool             `json:"disableAutoOpenBrowser" yaml:"disableAutoOpenBrowser"`
	Auth                   AuthConfig       `json:"auth" yaml:"auth"`
	Terminal               TerminalConfig   `json:"terminal" yaml:"terminal"`
	Developer              DeveloperConfig  `json:"developer" yaml:"developer"`
	UI                     UIConfig         `json:"ui" yaml:"ui"`
	Worktree               WorktreeConfig   `json:"worktree" yaml:"worktree"`
	Git                    GitConfig        `json:"git" yaml:"git"`
}

type bootstrapAuthConfig struct {
	SessionTTL string `json:"sessionTTL" yaml:"sessionTTL"`
}

type bootstrapTerminalConfig struct {
	IdleTimeout           string   `json:"idleTimeout" yaml:"idleTimeout"`
	MaxSessionsPerProject int      `json:"maxSessionsPerProject" yaml:"maxSessionsPerProject"`
	AllowedRoots          []string `json:"allowedRoots" yaml:"allowedRoots"`
	Encoding              string   `json:"encoding" yaml:"encoding"`
	ScrollbackBytes       int      `json:"scrollbackBytes" yaml:"scrollbackBytes"`
}

// bootstrapAppConfig contains only values required before config.db can be
// opened. Settings changed through the application are intentionally absent.
type bootstrapAppConfig struct {
	ConfigStoreVersion     int                     `json:"configStoreVersion,omitempty" yaml:"configStoreVersion,omitempty"`
	ServeAt                string                  `json:"serveAt" yaml:"serveAt"`
	Domain                 string                  `json:"domain" yaml:"domain"`
	RegisterOpen           bool                    `json:"registerOpen" yaml:"registerOpen"`
	WebURL                 string                  `json:"webUrl" yaml:"webUrl"`
	AttachmentSizeLimit    int64                   `json:"attachmentSizeLimit" yaml:"attachmentSizeLimit"`
	ImageCompress          bool                    `json:"imageCompress" yaml:"imageCompress"`
	LogFile                string                  `json:"logFile" yaml:"logFile"`
	LogLevel               string                  `json:"logLevel" yaml:"logLevel"`
	DBLogLevel             int                     `json:"dbLogLevel" yaml:"dbLogLevel"`
	CorsAllowOrigins       string                  `json:"corsAllowOrigins" yaml:"corsAllowOrigins"`
	UIOverwrite            string                  `json:"uiOverwrite" yaml:"uiOverwrite"`
	AutoMigrate            bool                    `json:"autoMigrate" yaml:"autoMigrate"`
	OpenAPIEnabled         bool                    `json:"openapiEnabled" yaml:"openapiEnabled"`
	DocsPath               string                  `json:"docsPath" yaml:"docsPath"`
	APITitle               string                  `json:"apiTitle" yaml:"apiTitle"`
	APIVersion             string                  `json:"apiVersion" yaml:"apiVersion"`
	AttachmentConfig       AttachmentConfig        `json:"attachmentConfig" yaml:"attachmentConfig"`
	DSN                    string                  `json:"dbUrl" yaml:"dbUrl"`
	PrintConfig            bool                    `json:"printConfig" yaml:"printConfig"`
	DisableAutoOpenBrowser bool                    `json:"disableAutoOpenBrowser" yaml:"disableAutoOpenBrowser"`
	Auth                   bootstrapAuthConfig     `json:"auth" yaml:"auth"`
	Terminal               bootstrapTerminalConfig `json:"terminal" yaml:"terminal"`
}

func newBootstrapAppConfig(config *AppConfig) bootstrapAppConfig {
	return bootstrapAppConfig{
		ConfigStoreVersion:     config.ConfigStoreVersion,
		ServeAt:                config.ServeAt,
		Domain:                 config.Domain,
		RegisterOpen:           config.RegisterOpen,
		WebURL:                 config.WebUrl,
		AttachmentSizeLimit:    config.AttachmentSizeLimit,
		ImageCompress:          config.ImageCompress,
		LogFile:                config.LogFile,
		LogLevel:               config.LogLevel,
		DBLogLevel:             config.DBLogLevel,
		CorsAllowOrigins:       config.CorsAllowOrigins,
		UIOverwrite:            config.UIOverwrite,
		AutoMigrate:            config.AutoMigrate,
		OpenAPIEnabled:         config.OpenAPIEnabled,
		DocsPath:               config.DocsPath,
		APITitle:               config.APITitle,
		APIVersion:             config.APIVersion,
		AttachmentConfig:       config.AttachmentConfig,
		DSN:                    config.DSN,
		PrintConfig:            config.PrintConfig,
		DisableAutoOpenBrowser: config.DisableAutoOpenBrowser,
		Auth: bootstrapAuthConfig{
			SessionTTL: config.Auth.SessionTTL,
		},
		Terminal: bootstrapTerminalConfig{
			IdleTimeout:           config.Terminal.IdleTimeout,
			MaxSessionsPerProject: config.Terminal.MaxSessionsPerProject,
			AllowedRoots:          append([]string(nil), config.Terminal.AllowedRoots...),
			Encoding:              config.Terminal.Encoding,
			ScrollbackBytes:       config.Terminal.ScrollbackBytes,
		},
	}
}

var configStore = koanf.New(".")

// configMu 保护对 configStore 和 activeConfigPath 的并发访问
var configMu sync.RWMutex

// activeConfigPath 存储实际加载的配置文件路径
var activeConfigPath string

// activeConfigExisted records whether the selected config file existed before
// ReadConfig loaded it. It is used to avoid creating a rollback copy for a
// brand-new installation.
var activeConfigExisted bool

// ReadConfig 会加载 config.yaml，若不存在则写入默认配置。
func ReadConfig() *AppConfig {
	// ReadConfig is normally called once at startup. Recreate the store so
	// repeated loads (tests and embedding) cannot retain keys omitted by a
	// later bootstrap-only config file.
	configStore = koanf.New(".")

	// 获取数据目录（npm 全局安装时使用 ~/.codekanban，否则使用 ./data）
	dataDir := GetDataDir()

	workDirConfig := "config.yaml"
	dataDirConfig := fmt.Sprintf("%s/config.yaml", dataDir)

	configPath := dataDirConfig
	if _, err := os.Stat(workDirConfig); err == nil {
		configPath = workDirConfig
	}
	_, activeConfigStatErr := os.Stat(configPath)
	activeConfigExisted = activeConfigStatErr == nil

	// 打印工作目录信息
	if cwd, err := os.Getwd(); err == nil {
		fmt.Printf("Working directory: %s\n", cwd)
	}
	fmt.Printf("Data directory: %s\n", dataDir)
	fmt.Printf("Config file: %s\n", configPath)
	fmt.Println()

	// Ensure data directory exists
	if err := os.MkdirAll(dataDir, 0755); err != nil {
		fmt.Printf("Failed to create data directory: %v\n", err)
	}

	defaults := AppConfig{
		ServeAt:             ":3007",
		Domain:              "127.0.0.1:3007",
		RegisterOpen:        true,
		WebUrl:              "/",
		AttachmentSizeLimit: 8192,
		ImageCompress:       true,
		LogFile:             fmt.Sprintf("%s/service.log", dataDir),
		LogLevel:            string(LogLevelInfo),
		CorsAllowOrigins:    "*",
		AutoMigrate:         true,
		OpenAPIEnabled:      true,
		DocsPath:            "/docs",
		APITitle:            "Code Kanban",
		APIVersion:          "1.0.0",
		AttachmentConfig: AttachmentConfig{
			UseS3: false,
		},
		DSN:                    fmt.Sprintf("%s/data.db", dataDir),
		PrintConfig:            false,
		DisableAutoOpenBrowser: false,
		Auth: AuthConfig{
			SessionTTL:     "720h",
			AccessRules:    DefaultAuthAccessConfig().AccessRules,
			ProxyHeader:    DefaultAuthProxyHeader,
			TrustedProxies: []string{},
		},
		Terminal: TerminalConfig{
			Shell: TerminalShellConfig{
				Windows: "pwsh.exe -NoLogo",
				Linux:   "/bin/bash",
				Darwin:  "/bin/zsh",
			},
			IdleTimeout:           "0s",
			MaxSessionsPerProject: 12,
			AllowedRoots:          []string{},
			Encoding:              "utf-8",
			ScrollbackBytes:       262144,
		},
		Developer: DeveloperConfig{
			EnableTerminalScrollback:               false,
			EnableTerminalStateSnapshot:            runtime.GOOS != "windows",
			WebSessionCodexClientName:              DefaultWebSessionCodexClientName,
			WebSessionCodexClientTitle:             DefaultWebSessionCodexClientTitle,
			WebSessionCodexClientVersion:           DefaultWebSessionCodexClientVersion,
			WebSessionCodexDefaultModel:            WebSessionCodexDefaultSetting,
			WebSessionCodexDefaultReasoningEffort:  WebSessionCodexDefaultSetting,
			WebSessionCodexDefaultPermissionLevel:  WebSessionCodexDefaultSetting,
			WebSessionCodexDefaultSyncMode:         WebSessionCodexDefaultSetting,
			WebSessionClaudeDefaultModel:           WebSessionCodexDefaultSetting,
			WebSessionClaudeDefaultReasoningEffort: WebSessionCodexDefaultSetting,
			WebSessionClaudeDefaultRuntime:         WebSessionCodexDefaultSetting,
			WebSessionPiDefaultModel:               WebSessionCodexDefaultSetting,
			WebSessionPiDefaultReasoningEffort:     WebSessionCodexDefaultSetting,
			WebSessionDevinDefaultModel:            WebSessionCodexDefaultSetting,
			WebSessionDevinDefaultReasoningEffort:  WebSessionCodexDefaultSetting,
			WebSessionDevinDefaultPermissionLevel:  WebSessionCodexDefaultSetting,
			WebSessionAgyAuthMode:                  "account",
			WebSessionAgyDefaultModel:              WebSessionCodexDefaultSetting,
			WebSessionAgyDefaultReasoningEffort:    WebSessionCodexDefaultSetting,
			WebSessionAgyDefaultPermissionLevel:    WebSessionCodexDefaultSetting,
			WebSessionAutoRetryDefaults:            NormalizeWebSessionAutoRetryDefaultsConfig(defaultWebSessionAutoRetryDefaultsConfig),
			WebSessionActiveCallTimeout:            NormalizeWebSessionActiveCallTimeoutConfig(defaultWebSessionActiveCallTimeoutConfig),
		},
		UI: UIConfig{
			PageTitle:            DefaultPageTitle,
			RecentProjectsLimit:  DefaultRecentProjectsLimit,
			DailyTipEnabled:      false,
			WebSessionQuickInput: NormalizeWebSessionQuickInputConfig(defaultWebSessionQuickInputConfig),
		},
		Worktree: WorktreeConfig{
			GlobalBaseDir:        "",
			GlobalDirNamePattern: "{projectName}-{branch}",
		},
		Git: NormalizeGitConfig(GitConfig{}),
	}

	lo.Must0(configStore.Load(structs.Provider(&defaults, "yaml"), nil))

	// 存储活动配置路径以供后续 WriteConfig 使用
	activeConfigPath = configPath

	fileConfigStore := koanf.New(".")
	provider := file.Provider(configPath)
	if err := configStore.Load(provider, yaml.Parser()); err != nil {
		fmt.Printf("Failed to read config: %v\n", err)
		if os.IsNotExist(err) {
			if writeErr := WriteBootstrapConfigToPath(&defaults, configPath); writeErr != nil {
				fmt.Printf("Failed to write default config: %v\n", writeErr)
			}
		} else {
			os.Exit(1)
		}
	} else {
		lo.Must0(fileConfigStore.Load(provider, yaml.Parser()))
	}

	config := defaults
	if err := configStore.Unmarshal("", &config); err != nil {
		fmt.Printf("Failed to parse config: %v\n", err)
		os.Exit(1)
	}

	// 规范化派生值，避免重复计算
	config.Auth = SanitizeAuthConfig(config.Auth)
	_ = config.Auth.SessionDuration()
	_ = config.Terminal.IdleDuration()
	pageTitle, err := NormalizePageTitle(config.UI.PageTitle)
	if err != nil {
		fmt.Printf("Invalid ui.pageTitle, falling back to %q: %v\n", DefaultPageTitle, err)
		pageTitle = DefaultPageTitle
	}
	config.UI.PageTitle = pageTitle
	config.UI.RecentProjectsLimit = NormalizeRecentProjectsLimit(config.UI.RecentProjectsLimit)
	config.UI.WebSessionQuickInput = NormalizeWebSessionQuickInputConfig(config.UI.WebSessionQuickInput)
	config.Developer = NormalizeDeveloperConfig(config.Developer)
	config.Git = NormalizeGitConfig(config.Git)
	if webSessionActiveCallTimeoutConfigNeedsRewrite(fileConfigStore) {
		writeConfig := WriteConfigToPath
		if config.ConfigStoreVersion >= CurrentConfigStoreVersion {
			writeConfig = WriteBootstrapConfigToPath
		}
		if writeErr := writeConfig(&config, configPath); writeErr != nil {
			fmt.Printf("Failed to rewrite migrated config: %v\n", writeErr)
		}
	}

	if config.PrintConfig {
		bootstrapStore := koanf.New(".")
		lo.Must0(bootstrapStore.Load(structs.Provider(newBootstrapAppConfig(&config), "yaml"), nil))
		bootstrapStore.Print()
	}

	return &config
}

func NormalizeRecentProjectsLimit(value int) int {
	if value == 0 {
		return DefaultRecentProjectsLimit
	}
	return min(max(value, 1), MaxRecentProjectsLimit)
}

func NormalizePageTitle(value string) (string, error) {
	for _, char := range value {
		if unicode.IsControl(char) {
			return "", fmt.Errorf("page title cannot contain control characters")
		}
	}
	normalized := strings.TrimSpace(value)
	if normalized == "" {
		return DefaultPageTitle, nil
	}
	if utf8.RuneCountInString(normalized) > MaxPageTitleRunes {
		return "", fmt.Errorf("page title cannot exceed %d characters", MaxPageTitleRunes)
	}
	return normalized, nil
}

func NormalizeWebSessionQuickInputConfig(config WebSessionQuickInputConfig) WebSessionQuickInputConfig {
	recentByProject := make(map[string][]string, len(config.RecentByProject))
	for projectID, recent := range config.RecentByProject {
		normalizedProjectID := strings.TrimSpace(projectID)
		if normalizedProjectID == "" {
			continue
		}
		normalizedRecent := normalizeWebSessionQuickInputItems(recent, WebSessionQuickInputRecentLimit)
		if len(normalizedRecent) == 0 {
			continue
		}
		recentByProject[normalizedProjectID] = normalizedRecent
	}

	return WebSessionQuickInputConfig{
		Pinned:          normalizeWebSessionQuickInputItems(config.Pinned, 0),
		Recent:          normalizeWebSessionQuickInputItems(config.Recent, WebSessionQuickInputRecentLimit),
		RecentByProject: recentByProject,
	}
}

func NormalizeDeveloperConfig(config DeveloperConfig) DeveloperConfig {
	// Client metadata keep an explicitly stored empty string as the opt-out
	// value; defaults for payloads written before these fields existed are
	// backfilled by key existence in the config store, not here.
	config.WebSessionCodexClientName = strings.TrimSpace(config.WebSessionCodexClientName)
	config.WebSessionCodexClientTitle = strings.TrimSpace(config.WebSessionCodexClientTitle)
	config.WebSessionCodexClientVersion = strings.TrimSpace(config.WebSessionCodexClientVersion)
	if !ValidCodexContextWindow(config.WebSessionCodexContextWindow) {
		config.WebSessionCodexContextWindow = 0
	}
	config.WebSessionCodexDefaultModel = normalizeWebSessionAgentDefaultModel(config.WebSessionCodexDefaultModel)
	config.WebSessionCodexDefaultReasoningEffort = normalizeWebSessionCodexReasoningEffort(
		config.WebSessionCodexDefaultReasoningEffort,
	)
	config.WebSessionCodexDefaultPermissionLevel = normalizeWebSessionCodexPermissionLevel(
		config.WebSessionCodexDefaultPermissionLevel,
	)
	config.WebSessionClaudeDefaultModel = normalizeWebSessionAgentDefaultModel(config.WebSessionClaudeDefaultModel)
	config.WebSessionClaudeDefaultReasoningEffort = normalizeWebSessionCodexReasoningEffort(
		config.WebSessionClaudeDefaultReasoningEffort,
	)
	config.WebSessionClaudeDefaultRuntime = normalizeWebSessionClaudeDefaultRuntime(
		config.WebSessionClaudeDefaultRuntime,
	)
	config.WebSessionPiDefaultModel = normalizeWebSessionAgentDefaultModel(config.WebSessionPiDefaultModel)
	config.WebSessionPiDefaultReasoningEffort = normalizeWebSessionCodexReasoningEffort(
		config.WebSessionPiDefaultReasoningEffort,
	)
	config.WebSessionDevinDefaultModel = normalizeWebSessionAgentDefaultModel(config.WebSessionDevinDefaultModel)
	config.WebSessionDevinDefaultReasoningEffort = normalizeWebSessionCodexReasoningEffort(
		config.WebSessionDevinDefaultReasoningEffort,
	)
	config.WebSessionDevinDefaultPermissionLevel = normalizeWebSessionCodexPermissionLevel(
		config.WebSessionDevinDefaultPermissionLevel,
	)
	config.WebSessionAgyAuthMode = strings.ToLower(strings.TrimSpace(config.WebSessionAgyAuthMode))
	if config.WebSessionAgyAuthMode != "api_key" {
		config.WebSessionAgyAuthMode = "account"
	}
	config.WebSessionAgyApiKey = strings.TrimSpace(config.WebSessionAgyApiKey)
	if !ValidAgyContextWindow(config.WebSessionAgyContextWindow) {
		config.WebSessionAgyContextWindow = 0
	}
	config.WebSessionAgyDefaultModel = normalizeWebSessionAgentDefaultModel(config.WebSessionAgyDefaultModel)
	config.WebSessionAgyDefaultReasoningEffort = normalizeWebSessionCodexReasoningEffort(config.WebSessionAgyDefaultReasoningEffort)
	config.WebSessionAgyDefaultPermissionLevel = normalizeWebSessionCodexPermissionLevel(config.WebSessionAgyDefaultPermissionLevel)
	switch strings.ToLower(strings.TrimSpace(config.WebSessionCodexDefaultSyncMode)) {
	case WebSessionCodexDefaultSetting:
		config.WebSessionCodexDefaultSyncMode = WebSessionCodexDefaultSetting
	case "deep":
		config.WebSessionCodexDefaultSyncMode = "deep"
	case "fast":
		config.WebSessionCodexDefaultSyncMode = "fast"
	default:
		config.WebSessionCodexDefaultSyncMode = WebSessionCodexDefaultSetting
	}
	config.WebSessionAutoRetryDefaults = NormalizeWebSessionAutoRetryDefaultsConfig(config.WebSessionAutoRetryDefaults)
	config.WebSessionActiveCallTimeout = NormalizeWebSessionActiveCallTimeoutConfig(config.WebSessionActiveCallTimeout)
	config.WebSessionPromptCacheRenewal = NormalizeWebSessionPromptCacheRenewalConfig(config.WebSessionPromptCacheRenewal)
	return config
}

func ValidCodexContextWindow(value int64) bool {
	return value == 0 || value == 512000 || value == 768000 || value == 1000000
}

func ValidAgyContextWindow(value int64) bool {
	return value == 0 || value == 200000 || value == 300000 || value == 500000 || value == 750000 || value == 1000000
}

func NormalizeWebSessionAutoRetryDefaultsConfig(config WebSessionAutoRetryDefaultsConfig) WebSessionAutoRetryDefaultsConfig {
	normalized := defaultWebSessionAutoRetryDefaultsConfig
	switch strings.ToLower(strings.TrimSpace(config.Scope)) {
	case "network_and_rate_limit", "all_failures":
		normalized.Scope = strings.ToLower(strings.TrimSpace(config.Scope))
	case DefaultWebSessionAutoRetryScope:
		normalized.Scope = DefaultWebSessionAutoRetryScope
	}
	switch strings.ToLower(strings.TrimSpace(config.Preset)) {
	case "aggressive_stop", "sustain_60s":
		normalized.Preset = strings.ToLower(strings.TrimSpace(config.Preset))
	case DefaultWebSessionAutoRetryPreset:
		normalized.Preset = DefaultWebSessionAutoRetryPreset
	}
	normalized.MaxAttempts = config.MaxAttempts
	if normalized.MaxAttempts < 0 {
		normalized.MaxAttempts = 0
	}
	if normalized.MaxAttempts > MaxWebSessionAutoRetryMaxAttempts {
		normalized.MaxAttempts = MaxWebSessionAutoRetryMaxAttempts
	}
	normalized.DispatchPendingOnFailure = config.DispatchPendingOnFailure
	return normalized
}

func MergeDeveloperConfig(current DeveloperConfig, incoming DeveloperConfig) DeveloperConfig {
	// Client metadata pass through verbatim: the settings UI always sends the
	// full payload, and an explicitly cleared field is the opt-out signal, so
	// preserving the previous value here would make clearing impossible.
	if strings.TrimSpace(incoming.WebSessionCodexDefaultModel) == "" {
		incoming.WebSessionCodexDefaultModel = current.WebSessionCodexDefaultModel
	}
	if strings.TrimSpace(incoming.WebSessionCodexDefaultReasoningEffort) == "" {
		incoming.WebSessionCodexDefaultReasoningEffort = current.WebSessionCodexDefaultReasoningEffort
	}
	if strings.TrimSpace(incoming.WebSessionCodexDefaultPermissionLevel) == "" {
		incoming.WebSessionCodexDefaultPermissionLevel = current.WebSessionCodexDefaultPermissionLevel
	}
	if strings.TrimSpace(incoming.WebSessionCodexDefaultSyncMode) == "" {
		incoming.WebSessionCodexDefaultSyncMode = current.WebSessionCodexDefaultSyncMode
	}
	if strings.TrimSpace(incoming.WebSessionClaudeDefaultModel) == "" {
		incoming.WebSessionClaudeDefaultModel = current.WebSessionClaudeDefaultModel
	}
	if strings.TrimSpace(incoming.WebSessionClaudeDefaultReasoningEffort) == "" {
		incoming.WebSessionClaudeDefaultReasoningEffort = current.WebSessionClaudeDefaultReasoningEffort
	}
	if strings.TrimSpace(incoming.WebSessionClaudeDefaultRuntime) == "" {
		incoming.WebSessionClaudeDefaultRuntime = current.WebSessionClaudeDefaultRuntime
	}
	if strings.TrimSpace(incoming.WebSessionPiDefaultModel) == "" {
		incoming.WebSessionPiDefaultModel = current.WebSessionPiDefaultModel
	}
	if strings.TrimSpace(incoming.WebSessionPiDefaultReasoningEffort) == "" {
		incoming.WebSessionPiDefaultReasoningEffort = current.WebSessionPiDefaultReasoningEffort
	}
	if strings.TrimSpace(incoming.WebSessionDevinDefaultModel) == "" {
		incoming.WebSessionDevinDefaultModel = current.WebSessionDevinDefaultModel
	}
	if strings.TrimSpace(incoming.WebSessionDevinDefaultReasoningEffort) == "" {
		incoming.WebSessionDevinDefaultReasoningEffort = current.WebSessionDevinDefaultReasoningEffort
	}
	if strings.TrimSpace(incoming.WebSessionDevinDefaultPermissionLevel) == "" {
		incoming.WebSessionDevinDefaultPermissionLevel = current.WebSessionDevinDefaultPermissionLevel
	}
	if strings.TrimSpace(incoming.WebSessionAgyAuthMode) == "" {
		incoming.WebSessionAgyAuthMode = current.WebSessionAgyAuthMode
	}
	if strings.TrimSpace(incoming.WebSessionAgyDefaultModel) == "" {
		incoming.WebSessionAgyDefaultModel = current.WebSessionAgyDefaultModel
	}
	if strings.TrimSpace(incoming.WebSessionAgyDefaultReasoningEffort) == "" {
		incoming.WebSessionAgyDefaultReasoningEffort = current.WebSessionAgyDefaultReasoningEffort
	}
	if strings.TrimSpace(incoming.WebSessionAgyDefaultPermissionLevel) == "" {
		incoming.WebSessionAgyDefaultPermissionLevel = current.WebSessionAgyDefaultPermissionLevel
	}
	if incoming.WebSessionAutoRetryDefaults == (WebSessionAutoRetryDefaultsConfig{}) {
		incoming.WebSessionAutoRetryDefaults = current.WebSessionAutoRetryDefaults
	}
	if incoming.WebSessionActiveCallTimeout == (WebSessionActiveCallTimeoutConfig{}) {
		incoming.WebSessionActiveCallTimeout = current.WebSessionActiveCallTimeout
	}
	if incoming.WebSessionPromptCacheRenewal == (WebSessionPromptCacheRenewalConfig{}) {
		incoming.WebSessionPromptCacheRenewal = current.WebSessionPromptCacheRenewal
	}
	return NormalizeDeveloperConfig(incoming)
}

func normalizeWebSessionAgentDefaultModel(value string) string {
	normalized := strings.TrimSpace(value)
	if normalized == "" || strings.EqualFold(normalized, WebSessionCodexDefaultSetting) {
		return WebSessionCodexDefaultSetting
	}
	return normalized
}

func normalizeWebSessionCodexReasoningEffort(value string) string {
	normalized := strings.ToLower(strings.TrimSpace(value))
	switch normalized {
	case WebSessionCodexDefaultSetting,
		WebSessionCodexModelDefaultEffort,
		"none",
		"minimal",
		"low",
		"medium",
		"high",
		"xhigh",
		"max",
		"ultra":
		return normalized
	default:
		return WebSessionCodexDefaultSetting
	}
}

func normalizeWebSessionClaudeDefaultRuntime(value string) string {
	normalized := strings.ToLower(strings.TrimSpace(value))
	switch normalized {
	case "claude", "ccr":
		return normalized
	default:
		return WebSessionCodexDefaultSetting
	}
}

func normalizeWebSessionCodexPermissionLevel(value string) string {
	normalized := strings.ToLower(strings.TrimSpace(value))
	switch normalized {
	case WebSessionCodexDefaultSetting, WebSessionCodexStandardPermission, "elevated", "yolo":
		return normalized
	default:
		return WebSessionCodexDefaultSetting
	}
}

func NormalizeWebSessionActiveCallTimeoutConfig(config WebSessionActiveCallTimeoutConfig) WebSessionActiveCallTimeoutConfig {
	normalized := defaultWebSessionActiveCallTimeoutConfig
	normalized.EnabledMode = normalizeSettingMode(config.EnabledMode)
	normalized.TimeoutMode = normalizeWebSessionActiveCallTimeoutMode(config.TimeoutMode)
	if config.CustomTimeoutSeconds != 0 {
		normalized.CustomTimeoutSeconds = clampWebSessionActiveCallTimeoutSeconds(config.CustomTimeoutSeconds)
	}
	if strings.TrimSpace(config.PromptTemplate) != "" {
		normalized.PromptTemplate = strings.TrimSpace(config.PromptTemplate)
	}
	if config.CallKinds != (WebSessionActiveCallTimeoutKindsConfig{}) {
		normalized.CallKinds = normalizeWebSessionActiveCallTimeoutKindsConfig(config.CallKinds)
	}
	return normalized
}

func normalizeWebSessionActiveCallTimeoutKindsConfig(
	config WebSessionActiveCallTimeoutKindsConfig,
) WebSessionActiveCallTimeoutKindsConfig {
	if config.UseDefault {
		return defaultWebSessionActiveCallTimeoutCallKindsConfig
	}
	return WebSessionActiveCallTimeoutKindsConfig{
		UseDefault: false,
		MCP:        config.MCP,
		Command:    config.Command,
		Tool:       config.Tool,
	}
}

func normalizeWebSessionActiveCallTimeoutMode(
	value WebSessionActiveCallTimeoutMode,
) WebSessionActiveCallTimeoutMode {
	switch strings.ToLower(strings.TrimSpace(string(value))) {
	case string(WebSessionActiveCallTimeoutModeCustom):
		return WebSessionActiveCallTimeoutModeCustom
	default:
		return WebSessionActiveCallTimeoutModeDefault
	}
}

func normalizeSettingMode(value SettingMode) SettingMode {
	switch strings.ToLower(strings.TrimSpace(string(value))) {
	case string(SettingModeOn):
		return SettingModeOn
	case string(SettingModeOff):
		return SettingModeOff
	default:
		return SettingModeDefault
	}
}

func clampWebSessionActiveCallTimeoutSeconds(value int) int {
	if value <= 0 {
		return DefaultWebSessionActiveCallTimeoutSeconds
	}
	if value < minWebSessionActiveCallTimeoutSeconds {
		return minWebSessionActiveCallTimeoutSeconds
	}
	return value
}

func effectiveWebSessionActiveCallTimeoutSeconds(config WebSessionActiveCallTimeoutConfig) int {
	normalized := NormalizeWebSessionActiveCallTimeoutConfig(config)
	if normalized.TimeoutMode == WebSessionActiveCallTimeoutModeCustom {
		return normalized.CustomTimeoutSeconds
	}
	return DefaultWebSessionActiveCallTimeoutSeconds
}

func webSessionActiveCallTimeoutConfigNeedsRewrite(store *koanf.Koanf) bool {
	if store == nil {
		return false
	}
	if store.Get("developer.webSessionActiveCallTimeout") == nil {
		return false
	}
	if store.Get("developer.webSessionActiveCallTimeout.timeoutSeconds") != nil {
		return true
	}
	if store.Get("developer.webSessionActiveCallTimeout.timeoutMode") == nil {
		return true
	}
	if !boolValueOrDefault(store.Get("developer.webSessionActiveCallTimeout.callKinds.useDefault"), false) {
		return false
	}
	if boolValueOrDefault(
		store.Get("developer.webSessionActiveCallTimeout.callKinds.mcp"),
		defaultWebSessionActiveCallTimeoutCallKindsConfig.MCP,
	) != defaultWebSessionActiveCallTimeoutCallKindsConfig.MCP {
		return true
	}
	if boolValueOrDefault(
		store.Get("developer.webSessionActiveCallTimeout.callKinds.command"),
		defaultWebSessionActiveCallTimeoutCallKindsConfig.Command,
	) != defaultWebSessionActiveCallTimeoutCallKindsConfig.Command {
		return true
	}
	if boolValueOrDefault(
		store.Get("developer.webSessionActiveCallTimeout.callKinds.tool"),
		defaultWebSessionActiveCallTimeoutCallKindsConfig.Tool,
	) != defaultWebSessionActiveCallTimeoutCallKindsConfig.Tool {
		return true
	}
	return false
}

func boolValueOrDefault(value any, fallback bool) bool {
	typed, ok := value.(bool)
	if !ok {
		return fallback
	}
	return typed
}

func normalizeWebSessionQuickInputItems(items []string, limit int) []string {
	if len(items) == 0 {
		return []string{}
	}

	normalized := make([]string, 0, len(items))
	seen := make(map[string]struct{}, len(items))

	for _, item := range items {
		trimmed := strings.TrimSpace(item)
		if trimmed == "" {
			continue
		}
		if _, exists := seen[trimmed]; exists {
			continue
		}
		normalized = append(normalized, trimmed)
		seen[trimmed] = struct{}{}
		if limit > 0 && len(normalized) >= limit {
			break
		}
	}

	return normalized
}

// UpdateConfig 提供原子更新运行时配置的能力，在锁内完成"修改+写库"操作。
// modifier 函数接收当前配置指针，可直接修改其字段。
// 修改完成后自动持久化到配置数据库。
func UpdateConfig(config *AppConfig, modifier func(*AppConfig)) error {
	configMu.Lock()
	defer configMu.Unlock()

	if config == nil || modifier == nil {
		return nil
	}
	if runtimeConfigDB == nil {
		return ErrConfigStoreNotInitialized
	}

	next, err := cloneAppConfig(config)
	if err != nil {
		return err
	}
	modifier(next)

	if err := runtimeConfigDB.persistRuntimeSettings(next); err != nil {
		return err
	}
	*config = *next
	return nil
}

// UpdateConfigAndQuickInput atomically persists runtime settings together with
// the complete quick-input history. It is reserved for backup restore; normal
// prompt recording uses the incremental config database API.
func UpdateConfigAndQuickInput(config *AppConfig, modifier func(*AppConfig)) error {
	configMu.Lock()
	defer configMu.Unlock()
	if config == nil || modifier == nil {
		return nil
	}
	if runtimeConfigDB == nil {
		return ErrConfigStoreNotInitialized
	}
	next, err := cloneAppConfig(config)
	if err != nil {
		return err
	}
	modifier(next)
	if err := runtimeConfigDB.persistRuntimeSettingsAndQuickInput(next); err != nil {
		return err
	}
	*config = *next
	return nil
}

func cloneAppConfig(config *AppConfig) (*AppConfig, error) {
	content, err := json.Marshal(config)
	if err != nil {
		return nil, fmt.Errorf("failed to clone config: %w", err)
	}
	var cloned AppConfig
	if err := json.Unmarshal(content, &cloned); err != nil {
		return nil, fmt.Errorf("failed to clone config: %w", err)
	}
	return &cloned, nil
}

// WriteConfigToPath 将配置写入指定路径
func WriteConfigToPath(config *AppConfig, path string) error {
	configMu.Lock()
	defer configMu.Unlock()
	return writeConfigToPathLocked(config, path)
}

// WriteBootstrapConfigToPath persists only values required to open the
// application and config.db. Runtime settings must never be written here.
func WriteBootstrapConfigToPath(config *AppConfig, path string) error {
	configMu.Lock()
	defer configMu.Unlock()
	return writeBootstrapConfigToPathLocked(config, path)
}

func writeBootstrapConfigToPathLocked(config *AppConfig, path string) error {
	if config == nil {
		return fmt.Errorf("config is required")
	}
	store := koanf.New(".")
	lo.Must0(store.Load(structs.Provider(newBootstrapAppConfig(config), "yaml"), nil))
	content, err := yaml.Parser().Marshal(store.Raw())
	if err != nil {
		return fmt.Errorf("failed to serialize bootstrap config: %w", err)
	}
	if err := writeFileAtomically(path, content, 0o644); err != nil {
		return fmt.Errorf("failed to write config file %s: %w", path, err)
	}
	return nil
}

func writeFileAtomically(path string, content []byte, mode os.FileMode) error {
	directory := filepath.Dir(path)
	if err := os.MkdirAll(directory, 0o755); err != nil {
		return err
	}
	temp, err := os.CreateTemp(directory, ".codekanban-config-*")
	if err != nil {
		return err
	}
	tempPath := temp.Name()
	defer os.Remove(tempPath)
	if err := temp.Chmod(mode); err != nil {
		_ = temp.Close()
		return err
	}
	if _, err := temp.Write(content); err != nil {
		_ = temp.Close()
		return err
	}
	if err := temp.Sync(); err != nil {
		_ = temp.Close()
		return err
	}
	if err := temp.Close(); err != nil {
		return err
	}
	return replaceFile(tempPath, path)
}

// writeConfigToPathLocked 不获取锁直接写入配置（调用者必须持有锁）
func writeConfigToPathLocked(config *AppConfig, path string) error {
	store := configStore
	if config != nil {
		store = koanf.New(".")
		lo.Must0(store.Load(structs.Provider(config, "yaml"), nil))
		configStore = store
	}

	content, err := yaml.Parser().Marshal(store.Raw())
	if err != nil {
		return fmt.Errorf("failed to serialize config: %w", err)
	}

	if err := writeFileAtomically(path, content, 0o644); err != nil {
		return fmt.Errorf("failed to write config file %s: %w", path, err)
	}
	return nil
}
