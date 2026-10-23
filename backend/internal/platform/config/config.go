// Package config 通过 YAML + 环境变量加载配置。
package config

import (
	"fmt"
	"strings"

	"github.com/spf13/viper"
)

// Config 汇总应用配置。
type Config struct {
	App       AppConfig       `mapstructure:"app"`
	Redis     RedisConfig     `mapstructure:"redis"`
	JWT       JWTConfig       `mapstructure:"jwt"`
	Auth      AuthConfig      `mapstructure:"auth"`
	// AnalysisHub 遥测数据智能分析服务（Python FastAPI）相关配置。
	AnalysisHub AnalysisHubConfig `mapstructure:"analysis_hub"`
	// DataSources 描述多个 SQL/时序数据源，键名固定为 "primary"（PG）、"telemetry"（TD）。
	DataSources DataSourceGroup `mapstructure:"datasources"`
}

// AppConfig 基础服务配置。
type AppConfig struct {
	Name string `mapstructure:"name"`
	Env  string `mapstructure:"env"`
	Port int    `mapstructure:"port"`
}

// DataSourceGroup 多数据源集合。
type DataSourceGroup struct {
	Primary   PostgresConfig  `mapstructure:"primary"`
	Telemetry TDConfig        `mapstructure:"telemetry"`
	// Judge 判读配置库（SQL Server：B_JUDGE_* / B_ALGORITHM / B_PARAM 等）
	// 未启用时日报配置页型号/规则/卫星树为空，执行报告会返回明确错误。
	Judge JudgeSQLServerConfig `mapstructure:"judge"`
}

// JudgeSQLServerConfig 判读库 SQL Server（可选）。
type JudgeSQLServerConfig struct {
	Enabled      bool   `mapstructure:"enabled"`
	Host         string `mapstructure:"host"`
	Port         int    `mapstructure:"port"`
	User         string `mapstructure:"user"`
	Password     string `mapstructure:"password"`
	Database     string `mapstructure:"database"`
	MaxOpenConns int    `mapstructure:"max_open_conns"`
	MaxIdleConns int    `mapstructure:"max_idle_conns"`
}

// DSN 返回 SQL Server 连接串（encrypt=disable，对齐源仓）。
func (c JudgeSQLServerConfig) DSN() string {
	return fmt.Sprintf("sqlserver://%s:%s@%s:%d?database=%s&encrypt=disable",
		c.User, c.Password, c.Host, c.Port, c.Database)
}

// RedisConfig Redis 配置。
type RedisConfig struct {
	Host     string `mapstructure:"host"`
	Port     int    `mapstructure:"port"`
	Password string `mapstructure:"password"`
	DB       int    `mapstructure:"db"`
}

// Addr 返回 host:port。
func (r RedisConfig) Addr() string {
	return fmt.Sprintf("%s:%d", r.Host, r.Port)
}

// JWTConfig JWT 签发与校验配置。
type JWTConfig struct {
	Secret   string `mapstructure:"secret"`
	Issuer   string `mapstructure:"issuer"`
	ExpireIn int    `mapstructure:"expire_in_minutes"`
}

// AuthConfig 第三方登录与认证策略配置。
type AuthConfig struct {
	DingTalk      DingTalkConfig      `mapstructure:"dingtalk"`
	Captcha       CaptchaConfig       `mapstructure:"captcha"`
	Guest         GuestConfig         `mapstructure:"guest"`
	Login         LoginConfig         `mapstructure:"login"`
}

// DingTalkConfig 钉钉 OAuth 配置。
type DingTalkConfig struct {
	AppKey    string `mapstructure:"app_key"`
	AppSecret string `mapstructure:"app_secret"`
	CorpID    string `mapstructure:"corp_id"`
	Redirect  string `mapstructure:"redirect"`
	// RootDeptID 企业根部门 ID。钉钉 v2 部门接口只返回下一级子部门，没有
	// 接口能一次拿全整棵树，必须从根开始客户端 BFS。不同企业根 dept_id
	// 不一定为 1，请通过此字段显式声明；缺省 fallback 到 1。
	RootDeptID int64 `mapstructure:"root_dept_id"`
	// AutoSyncOnStart 服务启动后是否立即触发一次同步（首次部署时把钉钉部门/用户拉取到本地）。
	// 默认 true；若已经同步过则会自动跳过，不重复拉取。
	// 日常运维建议设为 false，仅依赖 SyncCron 定时同步，避免每次重启都拉一次钉钉。
	AutoSyncOnStart bool `mapstructure:"auto_sync_on_start"`
	// SyncIntervalHours 自动同步周期（小时）。0 / 负数表示关闭调度器（仅启动同步一次）。
	// 保留字段：仅当 SyncCron 为空时才生效。
	SyncIntervalHours int `mapstructure:"sync_interval_hours"`
	// SyncCron 自动同步的 cron 表达式（5 字段：分 时 日 月 周）。
	// 默认 "0 3 * * *"（每天凌晨 3:00）。空字符串表示不启用定时调度。
	// 示例：
	//   "0 3 * * *"     每天 03:00
	//   "0 */6 * * *"   每 6 小时整点
	//   "30 2 * * 0"    每周日 02:30
	// 时间基准：服务器本地时区（time.Local）。
	SyncCron string `mapstructure:"sync_cron"`
}

// CaptchaConfig 图形验证码配置。
type CaptchaConfig struct {
	Enabled    bool `mapstructure:"enabled"`
	TTLSeconds int  `mapstructure:"ttl_seconds"`
	Length     int  `mapstructure:"length"`
	Width      int  `mapstructure:"width"`
	Height     int  `mapstructure:"height"`
}

// GuestConfig 游客池配置。
type GuestConfig struct {
	PoolSize   int `mapstructure:"pool_size"`
	LeaseHours int `mapstructure:"lease_hours"`
}

// LoginConfig 登录相关策略配置。
type LoginConfig struct {
	BlocklistTTLDays int `mapstructure:"blocklist_ttl_days"`
}

// PostgresConfig PostgreSQL 配置（基础数据库）。
type PostgresConfig struct {
	Host         string `mapstructure:"host"`
	Port         int    `mapstructure:"port"`
	User         string `mapstructure:"user"`
	Password     string `mapstructure:"password"`
	Name         string `mapstructure:"name"`
	SSLMode      string `mapstructure:"sslmode"`
	MaxOpenConns int    `mapstructure:"max_open_conns"`
	MaxIdleConns int    `mapstructure:"max_idle_conns"`
	// AutoMigrate 服务启动时是否自动跑 PG 迁移（建库 + 建表）。
	// 默认 true；运维可通过配置关闭以兼容外部 DBA 流程。
	AutoMigrate bool `mapstructure:"auto_migrate"`
}

// DSN 返回 PostgreSQL DSN 字符串。
func (d PostgresConfig) DSN() string {
	return fmt.Sprintf("host=%s port=%d user=%s password=%s dbname=%s sslmode=%s",
		d.Host, d.Port, d.User, d.Password, d.Name, d.SSLMode)
}

// TDConfig TDengine 时序数据库配置（遥测数据查询）。
type TDConfig struct {
	Host     string `mapstructure:"host"`
	Port     int    `mapstructure:"port"`
	User     string `mapstructure:"user"`
	Password string `mapstructure:"password"`
	DB       string `mapstructure:"db"`
	// URL 完整 REST URL，例如 http://10.67.206.150:6030。优先于 Host/Port 组合。
	URL    string `mapstructure:"url"`
	Secure bool   `mapstructure:"secure"`
}

// AnalysisHubConfig 遥测数据智能分析服务配置。
//
// 独立部署的 Python FastAPI 服务，提供参数分类、异常检测等 AI 能力。
// 后端 Interpretation 模块在本服务与前端之间充当中转：
//  1. 拉取 PG 中的 b_param/b_param_data 等基础数据；
//  2. 调用本服务的端点获取分析结果；
//  3. 在「使用分类」时把分类结果写回 b_param.para_type。
type AnalysisHubConfig struct {
	// BaseURL 主路由（Python AI 服务 base URL）。
	BaseURL string `mapstructure:"base_url"`
	// ClassifyPath 参数分类端点（相对路径，拼到 BaseURL 后）。
	ClassifyPath string `mapstructure:"classify_path"`
	// AnomalyPath 异常检测端点（相对路径，拼到 BaseURL 后）。
	AnomalyPath string `mapstructure:"anomaly_path"`
	// TimeoutSeconds 单次请求超时（秒），默认 60。
	TimeoutSeconds int `mapstructure:"timeout_seconds"`
}

// ClassifyURL 返回参数分类端点完整 URL。
func (a AnalysisHubConfig) ClassifyURL() string {
	return strings.TrimRight(a.BaseURL, "/") + "/" + strings.TrimLeft(a.ClassifyPath, "/")
}

// AnomalyURL 返回异常检测端点完整 URL。
func (a AnalysisHubConfig) AnomalyURL() string {
	return strings.TrimRight(a.BaseURL, "/") + "/" + strings.TrimLeft(a.AnomalyPath, "/")
}

// RESTBase 返回 REST 请求的 base URL。
func (t TDConfig) RESTBase() string {
	if t.URL != "" {
		return strings.TrimRight(t.URL, "/")
	}
	scheme := "http"
	if t.Secure {
		scheme = "https"
	}
	return fmt.Sprintf("%s://%s:%d", scheme, t.Host, t.Port)
}

// Load 加载配置，按 APP_ENV 选择配置文件。
func Load() (*Config, error) {
	v := viper.New()
	v.SetConfigName(getEnv())
	v.SetConfigType("yaml")
	v.AddConfigPath("./configs")
	v.AddConfigPath("../configs")
	v.AddConfigPath(".")

	v.SetEnvPrefix("APP")
	v.SetEnvKeyReplacer(strings.NewReplacer(".", "_"))
	v.AutomaticEnv()

	setDefaults(v)

	if err := v.ReadInConfig(); err != nil {
		if _, ok := err.(viper.ConfigFileNotFoundError); !ok {
			return nil, err
		}
	}

	var cfg Config
	if err := v.Unmarshal(&cfg); err != nil {
		return nil, err
	}
	return &cfg, nil
}

func getEnv() string {
	env := strings.ToLower(strings.TrimSpace(viper.GetString("APP_ENV")))
	if env == "" {
		return "dev"
	}
	return env
}

func setDefaults(v *viper.Viper) {
	v.SetDefault("app.name", "sat-telemetry-eval")
	v.SetDefault("app.env", "dev")
	v.SetDefault("app.port", 8001)
	v.SetDefault("redis.host", "127.0.0.1")
	v.SetDefault("redis.port", 6379)
	v.SetDefault("redis.password", "")
	v.SetDefault("redis.db", 0)
	v.SetDefault("jwt.secret", "change-me-in-production")
	v.SetDefault("jwt.issuer", "sat-telemetry-eval")
	v.SetDefault("jwt.expire_in_minutes", 43200) // 30 天
	v.SetDefault("datasources.primary.max_open_conns", 20)
	v.SetDefault("datasources.primary.max_idle_conns", 5)
	v.SetDefault("datasources.telemetry.port", 6030)
	v.SetDefault("datasources.telemetry.secure", false)
	v.SetDefault("auth.captcha.enabled", true)
	v.SetDefault("auth.captcha.ttl_seconds", 300)
	v.SetDefault("auth.captcha.length", 4)
	v.SetDefault("auth.captcha.width", 160)
	v.SetDefault("auth.captcha.height", 48)
	v.SetDefault("auth.guest.pool_size", 10000)
	v.SetDefault("auth.guest.lease_hours", 24)
	v.SetDefault("auth.login.blocklist_ttl_days", 1)
	v.SetDefault("auth.dingtalk.auto_sync_on_start", true)
	v.SetDefault("auth.dingtalk.sync_interval_hours", 2)
	v.SetDefault("auth.dingtalk.sync_cron", "0 3 * * *")
	v.SetDefault("datasources.primary.auto_migrate", true)
	// 遥测数据智能分析服务（Python FastAPI）。
	v.SetDefault("analysis_hub.base_url", "http://127.0.0.1:8002")
	v.SetDefault("analysis_hub.classify_path", "/analysis-hub/params/classify")
	v.SetDefault("analysis_hub.anomaly_path", "/analysis-hub/anomaly/analyze")
	v.SetDefault("analysis_hub.timeout_seconds", 60)
}
