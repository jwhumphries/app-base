// Package config loads the app configuration once, from BLANK_SLATE_*
// environment variables and an optional yaml file, into a validated Config.
// It is the only package that reads viper or the environment.
package config

import (
	"errors"
	"fmt"
	"log/slog"
	"strings"

	"github.com/spf13/afero"
	"github.com/spf13/viper"
)

// EnvPrefix is the prefix of every environment variable the app reads.
const EnvPrefix = "BLANK_SLATE"

// Config is the whole app configuration.
type Config struct {
	Addr          string `mapstructure:"addr"`
	LogLevel      string `mapstructure:"log_level"`
	DBPath        string `mapstructure:"db_path"`
	SecureCookies bool   `mapstructure:"secure_cookies"`
	// DevReloadURL is pinged by dev builds once the server listens, so Vite
	// reloads the browser. Ignored by release builds.
	DevReloadURL string `mapstructure:"dev_reload_url"`
}

// Load reads the defaults, then blank-slate.yaml in the working directory or
// the file given, both from fsys, then the environment. A missing default
// file is fine; a missing file that was asked for is an error.
func Load(fsys afero.Fs, file string) (Config, error) {
	v := viper.New()
	v.SetFs(fsys)
	v.SetDefault("addr", ":8080")
	v.SetDefault("log_level", "info")
	v.SetDefault("db_path", "/data/blank_slate.db")
	v.SetDefault("secure_cookies", false)
	v.SetDefault("dev_reload_url", "")
	v.SetEnvPrefix(EnvPrefix)
	v.SetEnvKeyReplacer(strings.NewReplacer(".", "_"))
	v.AutomaticEnv()

	if file != "" {
		v.SetConfigFile(file)
	} else {
		v.SetConfigName("blank-slate")
		v.SetConfigType("yaml")
		v.AddConfigPath(".")
	}
	if err := v.ReadInConfig(); err != nil {
		var notFound viper.ConfigFileNotFoundError
		if file != "" || !errors.As(err, &notFound) {
			return Config{}, fmt.Errorf("read config: %w", err)
		}
	}

	var cfg Config
	if err := v.Unmarshal(&cfg); err != nil {
		return Config{}, fmt.Errorf("decode config: %w", err)
	}
	if err := cfg.Validate(); err != nil {
		return Config{}, err
	}
	return cfg, nil
}

// Validate reports the first invalid setting.
func (c Config) Validate() error {
	if c.Addr == "" {
		return errors.New("addr is required")
	}
	if c.DBPath == "" {
		return errors.New("db_path is required")
	}
	var level slog.Level
	if err := level.UnmarshalText([]byte(c.LogLevel)); err != nil {
		return fmt.Errorf("log_level %q: want debug, info, warn or error", c.LogLevel)
	}
	return nil
}

// Level is LogLevel parsed; call Validate first.
func (c Config) Level() slog.Level {
	var level slog.Level
	_ = level.UnmarshalText([]byte(c.LogLevel))
	return level
}
