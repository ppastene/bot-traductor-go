# Bot Traductor para Discord (Go)

Bot para Discord desarrollado en Go que traduce mensajes, consulta el clima, información de las sondas Voyager y reporta el estado del sistema. 

Bot [originalmente desarrollado en Python](https://github.com/ppastene/bot-traductor)

## Comandos

- `!t <idioma> <texto>` — Traduce usando el servicio configurado en `TRANSLATOR_SERVICE` (google o deepl).
- `!clima ciudad` — Clima actual de una ciudad.
- `!clima ciudad, <pais, estado, region, ...>` — Clima con filtros para desambiguar ciudades.
- `!voyager1` / `!voyager2` / `!voyager compare` — Datos de las sondas Voyager.
- `!botstats` — Uptime, CPU, temperatura, RAM y carga del sistema.

## Configuración (.env)

```
DISCORD_TOKEN=
TRANSLATOR_SERVICE=google
DEEPL_TOKEN=
```

- `TRANSLATOR_SERVICE` acepta `google` (por defecto) o `deepl`.
- `DEEPL_TOKEN` solo se requiere si el servicio es `deepl`.

## Tecnologías

- Go v1.24
- DiscordGo
- gopsutil
- Open-Meteo (geocoding y pronóstico)
- Google Translate (endpoint no oficial) / DeepL API

## Ejecución

```bash
go build -o bot .
./bot
```
