package config

import (
	"os"
	"strconv"
	"strings"

	"github.com/joho/godotenv"
)

type Config struct {
	DiscordToken       string
	TranslatorServices []string
	DeepLToken         string
	GoogleCloudAPIKey  string
	CooldownLimit      int
	WindowMinutes      int
	CooldownMinutes    int
}

func Load() *Config {
	_ = godotenv.Load()
	return &Config{
		DiscordToken:       os.Getenv("DISCORD_TOKEN"),
		TranslatorServices: parsearServicios(os.Getenv("TRANSLATOR_SERVICES")),
		DeepLToken:         os.Getenv("DEEPL_TOKEN"),
		GoogleCloudAPIKey:  os.Getenv("GOOGLE_CLOUD_API_KEY"),
		CooldownLimit:      enteroConDefault("TRANSLATOR_COOLDOWN_LIMIT", 10),
		WindowMinutes:      enteroConDefault("TRANSLATOR_WINDOW_MINUTES", 5),
		CooldownMinutes:    enteroConDefault("TRANSLATOR_COOLDOWN_MINUTES", 15),
	}
}

// parsearServicios divide TRANSLATOR_SERVICES por comas respetando el orden,
// que define la prioridad: el primero es el principal y el resto respaldo.
func parsearServicios(bruto string) []string {
	servicios := []string{}
	for _, s := range strings.Split(bruto, ",") {
		s = strings.ToLower(strings.TrimSpace(s))
		if s != "" {
			servicios = append(servicios, s)
		}
	}
	return servicios
}

func enteroConDefault(clave string, defecto int) int {
	bruto := strings.TrimSpace(os.Getenv(clave))
	if bruto == "" {
		return defecto
	}
	n, err := strconv.Atoi(bruto)
	if err != nil || n <= 0 {
		return defecto
	}
	return n
}
