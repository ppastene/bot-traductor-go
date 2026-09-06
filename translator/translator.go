package translator

import (
	"fmt"
	"log/slog"
	"slices"
	"strings"
	"time"
)

const (
	ServiceGoogle      = "google"
	ServiceGoogleCloud = "googlecloud"
	ServiceDeepL       = "deepl"
)

// Translator abstrae los servicios de traduccion disponibles.
type Translator interface {
	// Translate traduce el texto desde el idioma de origen (auto) al idioma destino.
	Translate(targetLang, text string) (string, error)
	// Name devuelve el identificador del servicio (google o deepl).
	Name() string
}

// Options configura la cadena de servicios de traduccion.
type Options struct {
	// Services es la cadena EN ORDEN DE PRIORIDAD: el primero es el servicio
	// principal y los siguientes actuan como respaldo. Vacia equivale a [google].
	Services []string
	// DeepLToken credencial exigida cuando la cadena incluye a DeepL.
	DeepLToken string
	// GoogleCloudAPIKey credencial exigida cuando la cadena incluye al
	// servicio oficial de Google Cloud Translation (Basic v2).
	GoogleCloudAPIKey string
	// CooldownLimit traducciones dentro de CooldownWindow que activan el cooldown.
	CooldownLimit int
	// CooldownWindow ventana de conteo medida desde la primera traduccion.
	CooldownWindow time.Duration
	// CooldownPeriod duracion del cooldown derivando al servicio de respaldo.
	CooldownPeriod time.Duration
}

// New construye la cadena de traductores declarada en Options.Services.
// Con un solo servicio se devuelve directo; con varios, cada salto se protege
// con un Cooldown que deriva al siguiente servicio al agotar la ventana o al
// recibir cualquier error HTTP del servicio primario.
func New(opts Options) (Translator, error) {
	servicios := opts.Services
	if len(servicios) == 0 {
		servicios = []string{ServiceGoogle}
		slog.Warn("TRANSLATOR_SERVICES no definida; usando cadena por defecto",
			"servicios", strings.Join(servicios, ","))
	}

	vistos := make(map[string]bool, len(servicios))
	for _, s := range servicios {
		switch s {
		case ServiceGoogle, ServiceGoogleCloud, ServiceDeepL:
		default:
			return nil, fmt.Errorf("servicio de traduccion desconocido: %q (disponibles: %q, %q, %q)",
				s, ServiceGoogle, ServiceGoogleCloud, ServiceDeepL)
		}
		if vistos[s] {
			return nil, fmt.Errorf("servicio duplicado en TRANSLATOR_SERVICES: %q", s)
		}
		vistos[s] = true
	}

	if slices.Contains(servicios, ServiceDeepL) && opts.DeepLToken == "" {
		return nil, fmt.Errorf("la cadena incluye %q pero falta DEEPL_TOKEN en el archivo .env", ServiceDeepL)
	}
	if slices.Contains(servicios, ServiceGoogleCloud) && opts.GoogleCloudAPIKey == "" {
		return nil, fmt.Errorf("la cadena incluye %q pero falta GOOGLE_CLOUD_API_KEY en el archivo .env", ServiceGoogleCloud)
	}

	fabrica := map[string]func() Translator{
		ServiceGoogle:      func() Translator { return &Google{} },
		ServiceGoogleCloud: func() Translator { return NuevoGoogleCloud(opts.GoogleCloudAPIKey) },
		ServiceDeepL:       func() Translator { return &DeepL{token: opts.DeepLToken} },
	}

	actual := fabrica[servicios[len(servicios)-1]]()
	for i := len(servicios) - 2; i >= 0; i-- {
		actual = NuevoCooldown(fabrica[servicios[i]](), actual,
			opts.CooldownLimit, opts.CooldownWindow, opts.CooldownPeriod)
	}
	return actual, nil
}

// NombreActivo devuelve el servicio que atendio la ultima traduccion cuando el
// Translator lo expone (cadenas con respaldo); si no, su nombre fijo.
func NombreActivo(t Translator) string {
	if lc, ok := t.(interface{ LastName() string }); ok {
		if nombre := lc.LastName(); nombre != "" {
			return nombre
		}
	}
	return t.Name()
}

// HTTPError representa una respuesta de error HTTP de un servicio externo.
type HTTPError struct {
	StatusCode int
	Body       string
}

func (e *HTTPError) Error() string {
	if e.Body != "" {
		return fmt.Sprintf("HTTP %d: %s", e.StatusCode, e.Body)
	}
	return fmt.Sprintf("HTTP %d", e.StatusCode)
}
