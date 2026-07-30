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
	Primary  PostgresConfig `mapstructure:"primary"`
	Telemetry TDConfig      `mapstructure:"telemetry"`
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
	v.SetDefault("jwt.expire_in_minutes", 720)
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
}
