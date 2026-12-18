package config

import (
	"log/slog"
	"os"
	"path/filepath"
	"time"

	"pull/internal/unit"

	"github.com/adrg/xdg"
	"github.com/knadh/koanf/parsers/json"
	"github.com/knadh/koanf/providers/confmap"
	"github.com/knadh/koanf/providers/file"
	"github.com/knadh/koanf/v2"
	"github.com/spf13/cast"
)

const ProgressInterval = 200 * time.Millisecond

type config struct{ *koanf.Koanf }

var Config *config = &config{}

func (c *config) Load() error {
	*c = config{
		Koanf: koanf.New("/"),
	}

	err := c.Koanf.Load(confmap.Provider(map[string]any{
		Aria2Dir:                    xdg.UserDirs.Download,
		Aria2MaxConcurrentDownloads: 16,
		Aria2MaxConnectionPerServer: 8,
		Aria2SaveSession:            filepath.Join(xdg.StateHome, "pull", "aria2.session"),
		Aria2SaveSessionInterval:    30, // Seconds
	}, "/"), nil)
	if err != nil {
		return err
	}

	stateFile, err := xdg.StateFile("pull/config.json")
	if err != nil {
		return err
	}

	err = c.Koanf.Load(file.Provider(stateFile), json.Parser(), nil)
	if err != nil {
		slog.Info("failed to load config file", "error", err)
	}

	configFile, err := xdg.ConfigFile("pull/config.json")
	if err != nil {
		return err
	}

	err = c.Koanf.Load(file.Provider(configFile), json.Parser(), nil)
	if err != nil {
		slog.Info("failed to load config file", "error", err)
	}

	return nil
}

func (c *config) Save() error {
	payload, err := c.Marshal(json.Parser())
	if err != nil {
		return err
	}

	settignsFile, err := xdg.StateFile("pull/config.json")
	if err != nil {
		return err
	}

	return os.WriteFile(settignsFile, payload, 0o600)
}

func (c *config) DataSize(path string) unit.DataSize {
	v := c.Get(path)
	switch v := v.(type) {
	case unit.DataSize:
		return v
	case int64:
		return unit.DataSize(v)
	default:
		return unit.DataSize(cast.ToInt64(v))
	}
}

func (c *config) Aria2() map[string]string {
	v := c.Get("aria2")
	return cast.ToStringMapString(v)
}
