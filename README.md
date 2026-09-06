# Bot Traductor para Discord (Go)

Bot para Discord desarrollado en Go que traduce mensajes, consulta el clima, información de las sondas Voyager y reporta el estado del sistema. 

Bot [originalmente desarrollado en Python](https://github.com/ppastene/bot-traductor)

## Comandos

- `!t <idioma> <texto>` — Traduce usando la cadena de servicios definida en `TRANSLATOR_SERVICES` (google, deepl).
- `!clima ciudad` — Clima actual de una ciudad.
- `!clima ciudad, <pais, estado, region, ...>` — Clima con filtros para desambiguar ciudades.
- `!voyager1` / `!voyager2` / `!voyager compare` — Datos de las sondas Voyager.
- `!botstats` — Uptime, CPU, temperatura, RAM y carga del sistema.

## Configuración (.env)

```
DISCORD_TOKEN=
TRANSLATOR_SERVICES=google
GOOGLE_CLOUD_API_KEY=
DEEPL_TOKEN=
TRANSLATOR_COOLDOWN_LIMIT=10
TRANSLATOR_WINDOW_MINUTES=5
TRANSLATOR_COOLDOWN_MINUTES=15
```

- `TRANSLATOR_SERVICES` define la cadena de servicios **en orden de prioridad** (el primero es el principal, los siguientes actúan como respaldo). Disponibles: `google` (endpoint no oficial), `googlecloud` (API oficial de Google Cloud Translation), `deepl`. Vacía equivale a `google`.
- `GOOGLE_CLOUD_API_KEY` se exige si la cadena incluye `googlecloud`: activa la [Cloud Translation API](https://console.cloud.google.com/apis/library/translate.googleapis.com) y crea la key en [Credentials](https://console.cloud.google.com/apis/credentials). Primeros 500.000 caracteres/mes gratis (renovables), luego $20/M; puedes fijar un tope diario de cuota para no superar la capa gratuita.
- `DEEPL_TOKEN` se exige si la cadena incluye `deepl` ([deepl.com/pro-api](https://www.deepl.com/pro-api)).
- El mecanismo de cooldown protege al servicio principal: si se registran `TRANSLATOR_COOLDOWN_LIMIT` traducciones dentro de `TRANSLATOR_WINDOW_MINUTES` (contadas desde la primera traducción), o si el servicio principal devuelve cualquier error HTTP (429, 500, ...), se activa un cooldown de `TRANSLATOR_COOLDOWN_MINUTES` durante el cual todo sale por el servicio de respaldo. Si la ventana vence sin alcanzar el límite, el contador se reinicia.
- Las activaciones y el fin del cooldown quedan registrados en el log, y cada traducción exitosa reporta el servicio que efectivamente la atendió (`servicio=`).

## Tecnologías

- Go v1.24
- DiscordGo
- gopsutil
- Open-Meteo (geocoding y pronóstico)
- Google Translate (endpoint no oficial) / Google Cloud Translation API / DeepL API

## Ejecución

```bash
go build -o bot .
./bot
```
