package main

import (
	"context"
	"fmt"
	"io"
	"log/slog"
	"os"
	"os/signal"
	"strings"
	"sync"
	"syscall"
	"time"

	"llcl-traductor-bot/config"
	"llcl-traductor-bot/discord"
	"llcl-traductor-bot/translator"
)

func main() {
	slog.SetDefault(slog.New(&levelHandler{mu: &sync.Mutex{}, out: os.Stdout, level: slog.LevelInfo}))

	cfg := config.Load()

	if cfg.DiscordToken == "" {
		slog.Error("Falta DISCORD_TOKEN en el archivo .env")
		os.Exit(1)
	}

	tr, err := translator.New(translator.Options{
		Services:          cfg.TranslatorServices,
		DeepLToken:        cfg.DeepLToken,
		GoogleCloudAPIKey: cfg.GoogleCloudAPIKey,
		CooldownLimit:     cfg.CooldownLimit,
		CooldownWindow:    time.Duration(cfg.WindowMinutes) * time.Minute,
		CooldownPeriod:    time.Duration(cfg.CooldownMinutes) * time.Minute,
	})
	if err != nil {
		slog.Error("Error configurando el servicio de traducción", "error", err)
		os.Exit(1)
	}

	bot, err := discord.New(cfg.DiscordToken, tr)
	if err != nil {
		slog.Error("Error creando el bot de Discord", "error", err)
		os.Exit(1)
	}

	if err := bot.Start(); err != nil {
		slog.Error("Error conectando con Discord", "error", err)
		os.Exit(1)
	}
	slog.Info("Bot en línea. Presiona Ctrl+C para detenerlo.")

	sc := make(chan os.Signal, 1)
	signal.Notify(sc, syscall.SIGINT, syscall.SIGTERM)
	<-sc

	slog.Info("Deteniendo el bot...")
	if err := bot.Close(); err != nil {
		slog.Error("Error cerrando la sesión de Discord", "error", err)
	}
}

// levelHandler es un handler de slog que formatea los logs como
// [LEVEL] mensaje atributo=valor, similar al formato de la version Python.
type levelHandler struct {
	mu    *sync.Mutex
	out   io.Writer
	level slog.Leveler
	attrs []slog.Attr
}

func (h *levelHandler) Enabled(_ context.Context, level slog.Level) bool {
	return level >= h.level.Level()
}

func (h *levelHandler) Handle(_ context.Context, r slog.Record) error {
	h.mu.Lock()
	defer h.mu.Unlock()

	attrs := make([]string, 0, len(h.attrs)+r.NumAttrs())
	for _, a := range h.attrs {
		attrs = append(attrs, formatearAtributo(a))
	}
	r.Attrs(func(a slog.Attr) bool {
		attrs = append(attrs, formatearAtributo(a))
		return true
	})

	linea := fmt.Sprintf("[%s] %s", nombreNivel(r.Level), r.Message)
	if len(attrs) > 0 {
		linea += " " + strings.Join(attrs, " ")
	}

	_, err := fmt.Fprintln(h.out, linea)
	return err
}

func (h *levelHandler) WithAttrs(attrs []slog.Attr) slog.Handler {
	return &levelHandler{mu: h.mu, out: h.out, level: h.level, attrs: append(h.attrs, attrs...)}
}

func (h *levelHandler) WithGroup(_ string) slog.Handler {
	return h
}

func nombreNivel(level slog.Level) string {
	switch {
	case level >= slog.LevelError:
		return "ERROR"
	case level >= slog.LevelWarn:
		return "WARNING"
	case level >= slog.LevelInfo:
		return "INFO"
	default:
		return "DEBUG"
	}
}

func formatearAtributo(a slog.Attr) string {
	if a.Value.Kind() == slog.KindString {
		return fmt.Sprintf("%s=%q", a.Key, a.Value.String())
	}
	return fmt.Sprintf("%s=%v", a.Key, a.Value.Any())
}
