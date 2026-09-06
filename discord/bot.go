package discord

import (
	"errors"
	"fmt"
	"log/slog"
	"net"
	"strings"
	"time"

	"github.com/bwmarrin/discordgo"

	"llcl-traductor-bot/stats"
	"llcl-traductor-bot/translator"
	"llcl-traductor-bot/voyager"
	"llcl-traductor-bot/weather"
)

// Bot envuelve la sesion de Discord y el servicio de traduccion activo.
type Bot struct {
	session    *discordgo.Session
	translator translator.Translator
}

// New crea el bot de Discord con el token y el traductor configurado.
func New(token string, tr translator.Translator) (*Bot, error) {
	// Solo se muestran errores y warnings del gateway, como en la version Python
	discordgo.Logger = func(msgLvl, caller int, format string, a ...interface{}) {
		if msgLvl <= discordgo.LogWarning {
			slog.Warn(fmt.Sprintf("[discord] "+format, a...), "caller", caller)
		}
	}

	session, err := discordgo.New("Bot " + token)
	if err != nil {
		return nil, fmt.Errorf("creando sesión de Discord: %w", err)
	}
	session.Identify.Intents = discordgo.IntentsGuildMessages | discordgo.IntentsMessageContent

	return &Bot{session: session, translator: tr}, nil
}

// Start registra los handlers y abre la conexion con Discord.
func (b *Bot) Start() error {
	b.session.AddHandler(b.onReady)
	b.session.AddHandler(b.onMessage)

	if err := b.session.Open(); err != nil {
		return fmt.Errorf("conectando con Discord: %w", err)
	}
	return nil
}

// Close cierra la sesion de Discord.
func (b *Bot) Close() error {
	if err := b.session.Close(); err != nil {
		return fmt.Errorf("cerrando sesión de Discord: %w", err)
	}
	return nil
}

func (b *Bot) onReady(_ *discordgo.Session, r *discordgo.Ready) {
	slog.Info(fmt.Sprintf("Bot conectado como %s", r.User.Username))

	weather.StartCacheCleaner(time.Hour, slog.Default())
	slog.Info("Temporizador de limpieza de caché iniciado con éxito.")
}

func (b *Bot) onMessage(_ *discordgo.Session, m *discordgo.MessageCreate) {
	if m.Author == nil || m.Author.Bot {
		return
	}

	contenido := m.Content

	switch {
	case strings.HasPrefix(contenido, "!botstats"):
		b.send(m.ChannelID, stats.ObtenerBotStats())
	case strings.HasPrefix(contenido, "!t "):
		b.handleTraduccion(m.ChannelID, contenido)
	case strings.HasPrefix(contenido, "!voyager"):
		b.handleVoyager(m.ChannelID, contenido)
	case strings.HasPrefix(contenido, "!clima"):
		b.handleClima(m.ChannelID, contenido)
	}
}

func (b *Bot) handleTraduccion(channelID, contenido string) {
	inicio := time.Now()

	partes := strings.Fields(contenido)
	if len(partes) < 3 {
		b.send(channelID, "Uso: `!t <idioma> <texto>`")
		return
	}

	idioma := partes[1]
	texto := strings.Join(partes[2:], " ")

	traduccion, err := b.translator.Translate(idioma, texto)
	if err != nil {
		b.responderError("Traductor", "la traducción", idioma, err, channelID,
			"⚠️ Error al traducir",
			"⏳ La consulta tardó demasiado. Intentelo denuevo",
			"💥 Error con el bot de traducción")
		return
	}

	b.send(channelID, fmt.Sprintf("🌐 (%s) %s", idioma, traduccion))
	slog.Info("Bot Traductor: traducción exitosa",
		"servicio", translator.NombreActivo(b.translator),
		"idioma", idioma,
		"texto", truncar(texto, 50),
		"segundos", fmt.Sprintf("%.4f", time.Since(inicio).Seconds()))
}

func (b *Bot) handleVoyager(channelID, contenido string) {
	contenido = strings.TrimSpace(contenido)

	switch contenido {
	case "!voyager1":
		b.send(channelID, voyager.ObtenerVoyager("Voyager 1", "-31"))
	case "!voyager2":
		b.send(channelID, voyager.ObtenerVoyager("Voyager 2", "-32"))
	case "!voyager compare":
		v1 := voyager.ObtenerVoyager("Voyager 1", "-31")
		v2 := voyager.ObtenerVoyager("Voyager 2", "-32")
		b.send(channelID, fmt.Sprintf("🛰️ **Comparación Voyager**\n\n%s\n\n%s", v1, v2))
	default:
		b.send(channelID, "🚀 Comandos Voyager:\n`!voyager1`\n`!voyager2`\n`!voyager compare`")
	}
}

func (b *Bot) handleClima(channelID, contenido string) {
	inicio := time.Now()

	procesado := strings.TrimSpace(strings.TrimPrefix(contenido, "!clima"))
	if procesado == "" {
		b.send(channelID, "Uso:\n`!clima ciudad`\no\n`!clima ciudad, <pais, estado, region, prefectura, provincia, etc....>`")
		return
	}

	partes := []string{}
	for _, p := range strings.Split(procesado, ",") {
		partes = append(partes, strings.TrimSpace(p))
	}
	ciudad := partes[0]
	filtros := partes[1:]

	ciudades, err := weather.ObtenerCiudad(ciudad, filtros)
	if err != nil {
		b.responderError("Clima", "el flujo del clima", ciudad, err, channelID,
			"⚠️ Error obteniendo el clima",
			"⏳ La consulta tardó demasiado. Intentelo denuevo",
			"💥 Error con el bot del clima")
		return
	}

	if len(ciudades) == 0 {
		slog.Warn("Bot Clima: No se encontraron resultados", "ciudad", ciudad)
		b.send(channelID, "❌ Ciudad no encontrada")
		return
	}

	if len(ciudades) > 1 {
		slog.Info("Bot Clima: Múltiples opciones encontradas", "cantidad", len(ciudades))

		opciones := []string{}
		limite := 5
		if len(ciudades) < limite {
			limite = len(ciudades)
		}
		for i := 0; i < limite; i++ {
			r := ciudades[i]
			partesLoc := []string{r.Name}
			if r.Admin3 != "" && !strings.EqualFold(r.Admin3, r.Name) {
				partesLoc = append(partesLoc, r.Admin3)
			}
			if r.Admin2 != "" && !strings.EqualFold(r.Admin2, r.Name) && r.Admin2 != r.Admin3 {
				partesLoc = append(partesLoc, r.Admin2)
			}
			if r.Admin1 != "" && !strings.EqualFold(r.Admin1, r.Name) && r.Admin1 != r.Admin2 {
				partesLoc = append(partesLoc, r.Admin1)
			}
			ubicacion := strings.Join(partesLoc, ", ")
			opciones = append(opciones, fmt.Sprintf("**%d.** %s — %s", i+1, ubicacion, r.Country))
		}

		b.send(channelID, fmt.Sprintf(
			"⚠️ Hay varias ciudades llamadas **%s**.\n\nUsa:\n`!clima ciudad, <pais, estado, region, prefectura, provincia, etc....>`\n\n%s",
			ciudad, strings.Join(opciones, "\n")))
		return
	}

	c := ciudades[0]
	clima, err := weather.ObtenerClima(c.Latitude, c.Longitude)
	if err != nil {
		b.responderError("Clima", "el flujo del clima", ciudad, err, channelID,
			"⚠️ Error obteniendo el clima",
			"⏳ La consulta tardó demasiado. Intentelo denuevo",
			"💥 Error con el bot del clima")
		return
	}

	nombreCompleto := fmt.Sprintf("%s, %s", c.Name, c.Country)
	if c.Admin1 != "" {
		nombreCompleto = fmt.Sprintf("%s, %s, %s", c.Name, c.Admin1, c.Country)
	}

	b.send(channelID, weather.FormatoClima(nombreCompleto, clima.Current, clima.Daily))

	slog.Info("Bot Clima: Renderizado exitoso",
		"ciudad", nombreCompleto,
		"segundos", fmt.Sprintf("%.4f", time.Since(inicio).Seconds()))
}

// responderError clasifica el error (HTTP, timeout o generico) y responde
// con el mensaje emoji correspondiente, siempre registrandolo en el log.
func (b *Bot) responderError(flujo, operacion, contexto string, err error, channelID, msgHTTP, msgTimeout, msgGenerico string) {
	var httpTranslator *translator.HTTPError
	if errors.As(err, &httpTranslator) {
		slog.Warn(fmt.Sprintf("Bot %s: Error HTTP %d detectado en %s", flujo, httpTranslator.StatusCode, operacion),
			"contexto", contexto, "error", err)
		b.send(channelID, msgHTTP)
		return
	}

	var httpWeather *weather.HTTPError
	if errors.As(err, &httpWeather) {
		slog.Warn(fmt.Sprintf("Bot %s: Error HTTP %d detectado en %s", flujo, httpWeather.StatusCode, operacion),
			"contexto", contexto, "error", err)
		b.send(channelID, msgHTTP)
		return
	}

	var netErr net.Error
	if errors.As(err, &netErr) && netErr.Timeout() {
		slog.Error(fmt.Sprintf("Bot %s: Timeout de red esperando respuesta en %s", flujo, operacion),
			"contexto", contexto, "error", err)
		b.send(channelID, msgTimeout)
		return
	}

	slog.Error(fmt.Sprintf("Bot %s: Error imprevisto en el orquestador de %s", flujo, operacion),
		"contexto", contexto, "error", err)
	b.send(channelID, msgGenerico)
}

func (b *Bot) send(channelID, contenido string) {
	if _, err := b.session.ChannelMessageSend(channelID, contenido); err != nil {
		slog.Error("No se pudo enviar el mensaje", "canal", channelID, "error", err)
	}
}

func truncar(s string, max int) string {
	if len(s) > max {
		s = s[:max]
	}
	return s + "..."
}
