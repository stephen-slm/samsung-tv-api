package helpers

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"time"
)

const (
	configFilename = ".samsung-remote-tv.json"
	configMode     = 0o600
)

type Config struct {
	Token     string    `json:"token"`
	Mac       string    `json:"mac"`
	UpdatedAt time.Time `json:"updated_at"`
}

// secureConfiguration fixes permissions on legacy files before they are opened.
func secureConfiguration() error {
	info, err := os.Lstat(configFilename)
	if err != nil {
		return err
	}
	if !info.Mode().IsRegular() {
		return fmt.Errorf("%s is not a regular file", configFilename)
	}
	return os.Chmod(configFilename, configMode)
}

func LoadConfiguration() (Config, error) {
	if err := secureConfiguration(); err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return Config{}, nil
		}
		return Config{}, err
	}
	file, err := os.Open(configFilename)
	if err != nil {
		return Config{}, err
	}
	defer file.Close()

	var config Config
	if err := json.NewDecoder(file).Decode(&config); err != nil && !errors.Is(err, io.EOF) {
		return Config{}, fmt.Errorf("read TV configuration: %w", err)
	}
	return config, nil
}

func SaveConfiguration(config *Config) error {
	if err := secureConfiguration(); err != nil && !errors.Is(err, os.ErrNotExist) {
		return err
	}
	config.UpdatedAt = time.Now()
	data, err := json.MarshalIndent(config, "", "\t")
	if err != nil {
		return err
	}
	return os.WriteFile(configFilename, data, configMode)
}
