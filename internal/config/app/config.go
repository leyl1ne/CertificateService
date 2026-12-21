package app

import (
	"fmt"
	"os"

	"github.com/ilyakaznacheev/cleanenv"
	"github.com/leyl1ne/CertificateService/internal/infra/postgres"
	"github.com/leyl1ne/CertificateService/pkg/httpserver"
	"github.com/leyl1ne/CertificateService/pkg/logger"
)

type Config struct {
	App      AppConfig         `yaml:"app"`
	Server   httpserver.Config `yaml:"server"`
	Logger   logger.Config     `yaml:"logger"`
	Postgres postgres.Config   `yaml:"postgres"`
}

type AppConfig struct {
	Name        string `yaml:"name"        env:"APP_NAME"`
	Version     string `yaml:"version"     env:"APP_VERSION"`
	Environment string `yaml:"environment" env:"APP_ENV" env-default:"local"`
}

func LoadConfig() (*Config, error) {
	const op = "config.app.LoadConfig"

	configPath := os.Getenv("CONFIG_PATH")
	if configPath == "" {
		return nil, fmt.Errorf("%s: CONFIG_PATH environment variable is not set", op)
	}

	if _, err := os.Stat(configPath); err != nil {
		return nil, fmt.Errorf("%s: error opening config file: %w", op, err)
	}

	var cfg Config
	if err := cleanenv.ReadConfig(configPath, &cfg); err != nil {
		return nil, fmt.Errorf("%s: error reading config file: %w", op, err)
	}

	return &cfg, nil
}
