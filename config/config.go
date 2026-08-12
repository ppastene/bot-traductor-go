package config

import (
	"os"

	"github.com/joho/godotenv"
)

type Config struct {
	DiscordToken      string
	TranslatorService string
	DeepLToken        string
}

func Load() *Config {
	_ = godotenv.Load()
	return &Config{
		DiscordToken:      os.Getenv("DISCORD_TOKEN"),
		TranslatorService: os.Getenv("TRANSLATOR_SERVICE"),
		DeepLToken:        os.Getenv("DEEPL_TOKEN"),
	}
}
