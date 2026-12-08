package config_test

import (
	"resumetitan/internal/config"
	"testing"
)

// test structure for unit testing the env tests
type test struct {
	name    string
	env     map[string]string
	want    config.Config
	wantErr bool
}

// TestLoad written to test the environment variable loading functions
func TestLoad(t *testing.T) {
	tests := []test{
		{
			name: "valid custom values",
			env: map[string]string{
				"HOST": "0.0.0.0",
				"PORT": "8080",
			},
			want: config.Config{
				Host:         "0.0.0.0",
				Port:         "8080",
				DatabasePath: "./db/resumetitan.db",
				BackupDir:    "db/backups",
				BackupKeep:   7,
			},
			wantErr: false,
		},
		{
			name: "custom database path",
			env: map[string]string{
				"DATABASE_PATH": "/data/resumetitan.db",
			},
			want: config.Config{
				Host:         "0.0.0.0",
				Port:         "8080",
				DatabasePath: "/data/resumetitan.db",
				BackupDir:    "/data/backups",
				BackupKeep:   7,
			},
			wantErr: false,
		},
		{
			name: "custom backup settings",
			env: map[string]string{
				"BACKUP_DIR":  "/mnt/offsite",
				"BACKUP_KEEP": "3",
			},
			want: config.Config{
				Host:         "0.0.0.0",
				Port:         "8080",
				DatabasePath: "./db/resumetitan.db",
				BackupDir:    "/mnt/offsite",
				BackupKeep:   3,
			},
			wantErr: false,
		},
		{
			name: "invalid backup keep returns error",
			env: map[string]string{
				"BACKUP_KEEP": "0",
			},
			want:    config.Config{},
			wantErr: true,
		},
		{
			name: "invalid port returns error",
			env: map[string]string{
				"PORT": "abcd",
			},
			want:    config.Config{},
			wantErr: true,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Setenv("HOST", "")
			t.Setenv("PORT", "")
			t.Setenv("DATABASE_PATH", "")
			t.Setenv("BACKUP_DIR", "")
			t.Setenv("BACKUP_KEEP", "")

			for k, v := range tt.env {
				t.Setenv(k, v)
			}

			got, err := config.Load()

			if (err != nil) != tt.wantErr {
				t.Fatalf("Load() error = %v, wantErr %v", err, tt.wantErr)
			}

			if got != tt.want {
				t.Errorf("Load() = %+v, want %+v", got, tt.want)
			}
		})
	}
}
