package config

import (
	"os"
	"path/filepath"
	"pull/internal/unit"
	"time"

	"github.com/adrg/xdg"
	"github.com/knadh/koanf/parsers/json"
	"github.com/knadh/koanf/providers/confmap"
	"github.com/knadh/koanf/providers/file"
	"github.com/knadh/koanf/v2"
	"github.com/spf13/cast"
)

const (
	KeyMaxConnsPerServer = "downloads/max-connection-per-server"
	KeyMaxConnsPerFile   = "downloads/max-connection-per-file"
	KeyMinChunkSize      = "downloads/min-chunk-size"
	KeyMaxChunkSize      = "downloads/max-chunk-size"
	KeyInOrder           = "downloads/ordered-download"
	KeyIncompleteDir     = "downloads/incomplete-dir"
	KeyMaxRetries        = "downloads/max-retry"
	KeyRetryBackoff      = "downloads/max-retry-backoff"
	KeyStallTimeout      = "downloads/stall-timeout"
	KeyStatTimeout       = "downloads/state-timeout"
)

const ProgressInterval = 200 * time.Millisecond

type config struct{ *koanf.Koanf }

var Config *config = &config{}

func (c *config) Load() error {
	*c = config{
		Koanf: koanf.New("/"),
	}

	err := c.Koanf.Load(confmap.Provider(map[string]any{
		KeyMaxConnsPerServer: 16,
		KeyMaxConnsPerFile:   8,
		KeyMinChunkSize:      1 * unit.MiB,
		KeyMaxChunkSize:      16 * unit.MiB,
		KeyInOrder:           false,
		KeyIncompleteDir:     filepath.Join(xdg.DataHome, "pull/incomplete"),
		KeyMaxRetries:        8,
		KeyRetryBackoff:      500 * time.Millisecond,
		KeyStatTimeout:       30 * time.Second,
		KeyStallTimeout:      30 * time.Second,
	}, "/"), nil)
	if err != nil {
		return err
	}

	stateFile, err := xdg.StateFile("pull/config.json")
	if err != nil {
		return err
	}
	c.Koanf.Load(file.Provider(stateFile), json.Parser(), nil)

	configFile, err := xdg.ConfigFile("pull/config.json")
	if err != nil {
		return err
	}
	c.Koanf.Load(file.Provider(configFile), json.Parser(), nil)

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

	return os.WriteFile(settignsFile, payload, 0o644)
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
