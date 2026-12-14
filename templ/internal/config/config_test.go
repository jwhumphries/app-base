package config

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestLoad(t *testing.T) {
	tests := []struct {
		name    string
		env     map[string]string
		yaml    string
		want    Config
		wantErr string
	}{
		{
			name: "defaults",
			want: Config{Addr: ":8080", LogLevel: "info", DBPath: "/data/blank_slate.db"},
		},
		{
			name: "environment overrides defaults",
			env:  map[string]string{"BLANK_SLATE_ADDR": ":9000", "BLANK_SLATE_SECURE_COOKIES": "true", "BLANK_SLATE_LOG_LEVEL": "debug", "BLANK_SLATE_DEV_RELOAD_URL": "http://vite:5173/__dev/reload"},
			want: Config{Addr: ":9000", LogLevel: "debug", DBPath: "/data/blank_slate.db", SecureCookies: true, DevReloadURL: "http://vite:5173/__dev/reload"},
		},
		{
			name: "yaml file overrides defaults",
			yaml: "db_path: /tmp/x.db\nlog_level: warn\n",
			want: Config{Addr: ":8080", LogLevel: "warn", DBPath: "/tmp/x.db"},
		},
		{
			name: "environment beats yaml",
			env:  map[string]string{"BLANK_SLATE_LOG_LEVEL": "error"},
			yaml: "log_level: warn\n",
			want: Config{Addr: ":8080", LogLevel: "error", DBPath: "/data/blank_slate.db"},
		},
		{
			name:    "bad log level",
			env:     map[string]string{"BLANK_SLATE_LOG_LEVEL": "loud"},
			wantErr: `log_level "loud"`,
		},
		{
			name:    "empty db path",
			yaml:    "db_path: \"\"\n",
			wantErr: "db_path is required",
		},
		{
			name:    "malformed yaml",
			yaml:    "log_level: [\n",
			wantErr: "read config",
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Chdir(t.TempDir())
			for k, v := range tt.env {
				t.Setenv(k, v)
			}
			if tt.yaml != "" {
				if err := os.WriteFile("blank-slate.yaml", []byte(tt.yaml), 0o600); err != nil {
					t.Fatal(err)
				}
			}

			got, err := Load("")

			if tt.wantErr != "" {
				if err == nil || !strings.Contains(err.Error(), tt.wantErr) {
					t.Fatalf("Load error = %v, want it to contain %q", err, tt.wantErr)
				}
				return
			}
			if err != nil {
				t.Fatalf("Load: %v", err)
			}
			if got != tt.want {
				t.Fatalf("Load = %+v, want %+v", got, tt.want)
			}
		})
	}
}

func TestLoadExplicitFileMustExist(t *testing.T) {
	if _, err := Load(filepath.Join(t.TempDir(), "missing.yaml")); err == nil {
		t.Fatal("Load of a missing --config file succeeded, want an error")
	}
}

func TestLoadExplicitFile(t *testing.T) {
	path := filepath.Join(t.TempDir(), "custom.yml")
	if err := os.WriteFile(path, []byte("addr: :7000\n"), 0o600); err != nil {
		t.Fatal(err)
	}

	cfg, err := Load(path)
	if err != nil {
		t.Fatalf("Load: %v", err)
	}
	if cfg.Addr != ":7000" {
		t.Fatalf("Addr = %q, want :7000", cfg.Addr)
	}
}
