package config

import (
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
)

// Config holds non-secret user configuration persisted on disk.
type Config struct {
	DefaultTeamID     string   `json:"default_team_id,omitempty"`
	NotifyDMs         bool     `json:"notify_dms"`
	NotifyMentions    bool     `json:"notify_mentions"`
	NotifyThreads     bool     `json:"notify_threads"`
	MutedChannels     []string `json:"muted_channels,omitempty"`
	MarkReadDebounceS int      `json:"mark_read_debounce_s"`
	AutoUpdate        bool     `json:"auto_update,omitempty"`
}

// DefaultConfig returns sensible defaults tuned for low-noise Rex notifications.
func DefaultConfig() Config {
	return Config{
		NotifyDMs:         true,
		NotifyMentions:    true,
		NotifyThreads:     true,
		MarkReadDebounceS: 3,
	}
}

// Paths describes all runtime filesystem paths for slack-rex.
type Paths struct {
	DataDir     string
	DBPath      string
	SocketPath  string
	PIDPath     string
	ConfigPath  string
	LogPath     string
	FilesDir    string
	FallbackKey string
}

// ResolvePaths computes the runtime paths, honoring SLACK_REX_HOME when set.
func ResolvePaths() (Paths, error) {
	base := os.Getenv("SLACK_REX_HOME")
	if base == "" {
		cfgDir, err := os.UserConfigDir()
		if err != nil {
			home, herr := os.UserHomeDir()
			if herr != nil {
				return Paths{}, err
			}
			cfgDir = filepath.Join(home, ".config")
		}
		base = filepath.Join(cfgDir, "slack-rex")
	}
	return Paths{
		DataDir:     base,
		DBPath:      filepath.Join(base, "cache.db"),
		SocketPath:  filepath.Join(base, "daemon.sock"),
		PIDPath:     filepath.Join(base, "daemon.pid"),
		ConfigPath:  filepath.Join(base, "config.json"),
		LogPath:     filepath.Join(base, "daemon.log"),
		FilesDir:    filepath.Join(base, "files"),
		FallbackKey: filepath.Join(base, "credentials.json"),
	}, nil
}

// EnsureDirs creates the data and attachment cache directories with 0700 perms.
func (p Paths) EnsureDirs() error {
	if err := os.MkdirAll(p.DataDir, 0o700); err != nil {
		return err
	}
	return os.MkdirAll(p.FilesDir, 0o700)
}

// Load reads config.json, returning defaults if the file does not exist yet.
func Load(path string) (Config, error) {
	cfg := DefaultConfig()
	data, err := os.ReadFile(path)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return cfg, nil
		}
		return cfg, err
	}
	if err := json.Unmarshal(data, &cfg); err != nil {
		return cfg, err
	}
	if cfg.MarkReadDebounceS <= 0 {
		cfg.MarkReadDebounceS = 3
	}
	return cfg, nil
}

// Save atomically persists config.json with 0600 permissions.
func Save(path string, cfg Config) error {
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		return err
	}
	data, err := json.MarshalIndent(cfg, "", "  ")
	if err != nil {
		return err
	}
	tmp := path + ".tmp"
	if err := os.WriteFile(tmp, append(data, '\n'), 0o600); err != nil {
		return err
	}
	return os.Rename(tmp, path)
}
