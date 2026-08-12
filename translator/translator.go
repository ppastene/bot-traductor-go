package translator

import "fmt"

const (
	ServiceGoogle = "google"
	ServiceDeepL  = "deepl"
)

// Translator abstrae los servicios de traduccion disponibles.
type Translator interface {
	// Translate traduce el texto desde el idioma de origen (auto) al idioma destino.
	Translate(targetLang, text string) (string, error)
	// Name devuelve el identificador del servicio (google o deepl).
	Name() string
}

// New crea el servicio de traduccion configurado via TRANSLATOR_SERVICE.
// Por defecto (vacio) se usa Google. Si se elige deepl y falta DEEPL_TOKEN, falla.
func New(service, deepLToken string) (Translator, error) {
	switch service {
	case ServiceDeepL:
		if deepLToken == "" {
			return nil, fmt.Errorf("el servicio configurado es %q pero falta DEEPL_TOKEN en el archivo .env", service)
		}
		return &DeepL{token: deepLToken}, nil
	case "", ServiceGoogle:
		return &Google{}, nil
	default:
		return nil, fmt.Errorf("servicio de traduccion desconocido: %q (usar %q o %q)", service, ServiceGoogle, ServiceDeepL)
	}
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
