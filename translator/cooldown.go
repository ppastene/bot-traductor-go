package translator

import (
	"errors"
	"log/slog"
	"sync"
	"time"
)

// Cooldown protege al servicio primario de una cadena: cuenta sus traducciones
// dentro de una ventana medida desde la primera peticion. Si se alcanza el
// limite dentro de la ventana, o si el primario devuelve cualquier error HTTP,
// activa un cooldown durante el cual todas las traducciones salen por el
// servicio de respaldo. El estado vive en memoria y se evalua bajo demanda
// (sin goroutines): cada peticion compara time.Now() contra la fecha limite.
type Cooldown struct {
	primary  Translator
	fallback Translator

	limite   int
	ventana  time.Duration
	duracion time.Duration

	mu            sync.Mutex
	contador      int
	ventanaInicio time.Time
	cooldownHasta time.Time
	ultimo        string
}

// NuevoCooldown envuelve primary (servicio principal) con fallback como
// respaldo: tras limite traducciones en ventana, o ante un error HTTP del
// primario, deriva a fallback por duracion.
func NuevoCooldown(primary, fallback Translator, limite int, ventana, duracion time.Duration) *Cooldown {
	return &Cooldown{
		primary:  primary,
		fallback: fallback,
		limite:   limite,
		ventana:  ventana,
		duracion: duracion,
	}
}

func (c *Cooldown) Name() string { return c.primary.Name() }

// LastName devuelve el servicio que atendio la ultima traduccion.
func (c *Cooldown) LastName() string {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.ultimo
}

func (c *Cooldown) Translate(targetLang, text string) (string, error) {
	c.mu.Lock()
	now := time.Now()

	switch {
	case !c.cooldownHasta.IsZero() && now.Before(c.cooldownHasta):
		return c.derivarLocked(targetLang, text)
	case !c.cooldownHasta.IsZero():
		slog.Info("Bot Traductor: cooldown finalizado", "servicio", c.primary.Name())
		c.cooldownHasta = time.Time{}
		c.contador = 0
		c.ventanaInicio = time.Time{}
	}

	if c.ventanaInicio.IsZero() {
		c.ventanaInicio = now
	} else if now.Sub(c.ventanaInicio) >= c.ventana {
		// La ventana vencio sin alcanzar el limite: reiniciar el conteo y
		// reabrir la ventana a partir de esta peticion.
		c.contador = 0
		c.ventanaInicio = now
	}

	if c.contador+1 >= c.limite {
		c.activarLocked("limite alcanzado", nil)
		return c.derivarLocked(targetLang, text)
	}

	primario := c.primary
	c.mu.Unlock()

	traduccion, err := primario.Translate(targetLang, text)
	if err == nil {
		// Solo cuentan las traducciones efectivamente servidas por el primario.
		c.mu.Lock()
		c.contador++
		c.ultimo = primario.Name()
		c.mu.Unlock()
		return traduccion, nil
	}

	var httpErr *HTTPError
	if errors.As(err, &httpErr) {
		c.mu.Lock()
		c.activarLocked("error HTTP", httpErr)
		return c.derivarLocked(targetLang, text)
	}

	// Errores no HTTP (timeout de red, JSON invalido, ...) no activan cooldown.
	return traduccion, err
}

// activarLocked fija la fecha fin del cooldown y registra el motivo en el log.
// Requiere el mutex tomado.
func (c *Cooldown) activarLocked(motivo string, httpErr *HTTPError) {
	c.cooldownHasta = time.Now().Add(c.duracion)
	c.contador = 0
	c.ventanaInicio = time.Time{}

	attrs := []any{
		"servicio", c.primary.Name(),
		"motivo", motivo,
	}
	if httpErr != nil {
		attrs = append(attrs, "status", httpErr.StatusCode)
	}
	attrs = append(attrs,
		"duracion", c.duracion.String(),
		"respaldo", c.fallback.Name())
	slog.Warn("Bot Traductor: cooldown activado", attrs...)
}

// derivarLocked delega en el respaldo dejando constancia del servicio usado.
// Libera el mutex y devuelve la respuesta del respaldo tal cual; si este
// tambien falla el error se propaga hacia Discord.
func (c *Cooldown) derivarLocked(targetLang, text string) (string, error) {
	c.ultimo = c.fallback.Name()
	fallback := c.fallback
	c.mu.Unlock()
	return fallback.Translate(targetLang, text)
}
