package translator

import (
	"io"
	"log/slog"
	"net"
	"strings"
	"testing"
	"time"
)

func TestMain(m *testing.M) {
	slog.SetDefault(slog.New(slog.NewTextHandler(io.Discard, nil)))
	m.Run()
}

type traductorFalso struct {
	nombre   string
	fn       func(llamada int) (string, error)
	llamadas int
}

func nuevoFalso(nombre string, fn func(llamada int) (string, error)) *traductorFalso {
	if fn == nil {
		fn = func(int) (string, error) { return "traducido", nil }
	}
	return &traductorFalso{nombre: nombre, fn: fn}
}

func (t *traductorFalso) Translate(_, _ string) (string, error) {
	t.llamadas++
	return t.fn(t.llamadas)
}

func (t *traductorFalso) Name() string { return t.nombre }

// errorRed simula un timeout de red (no HTTP) como los que devuelve http.Client.
type errorRed struct{}

func (errorRed) Error() string   { return "timeout de red" }
func (errorRed) Timeout() bool   { return true }
func (errorRed) Temporary() bool { return false }

var _ net.Error = errorRed{}

func TestCooldownDisparaPorLimiteDentroDeVentana(t *testing.T) {
	hora := time.Hour
	p := nuevoFalso("primario", nil)
	f := nuevoFalso("respaldo", nil)
	c := NuevoCooldown(p, f, 3, hora, hora)

	for i := 0; i < 2; i++ {
		if _, err := c.Translate("ja", "hola"); err != nil {
			t.Fatalf("traduccion %d: error inesperado: %v", i+1, err)
		}
	}
	if p.llamadas != 2 || f.llamadas != 0 {
		t.Fatalf("antes del limite debieron ir 2 al primario y 0 al respaldo; hay primario=%d respaldo=%d", p.llamadas, f.llamadas)
	}

	if _, err := c.Translate("ja", "hola"); err != nil {
		t.Fatalf("traduccion que dispara el cooldown: error inesperado: %v", err)
	}
	if p.llamadas != 2 || f.llamadas != 1 {
		t.Fatalf("la peticion limite debio salir por el respaldo; hay primario=%d respaldo=%d", p.llamadas, f.llamadas)
	}
	if obtenido := NombreActivo(c); obtenido != "respaldo" {
		t.Fatalf("NombreActivo = %q, se esperaba %q", obtenido, "respaldo")
	}
}

func TestCooldownVentanaVencidaReiniciaContador(t *testing.T) {
	p := nuevoFalso("primario", nil)
	f := nuevoFalso("respaldo", nil)
	c := NuevoCooldown(p, f, 2, 40*time.Millisecond, time.Hour)

	if _, err := c.Translate("en", "uno"); err != nil {
		t.Fatalf("primera traduccion: %v", err)
	}
	time.Sleep(60 * time.Millisecond)

	if _, err := c.Translate("en", "dos"); err != nil {
		t.Fatalf("segunda traduccion tras vencer la ventana: %v", err)
	}
	if p.llamadas != 2 || f.llamadas != 0 {
		t.Fatalf("la ventana vencida debe reiniciar el conteo; hay primario=%d respaldo=%d", p.llamadas, f.llamadas)
	}
}

func TestCooldownSeActivaPorErrorHTTP(t *testing.T) {
	p := nuevoFalso("primario", func(int) (string, error) {
		return "", &HTTPError{StatusCode: 500, Body: "boom"}
	})
	f := nuevoFalso("respaldo", nil)
	c := NuevoCooldown(p, f, 5, time.Hour, time.Hour)

	if _, err := c.Translate("es", "hola"); err != nil {
		t.Fatalf("el respaldo debio atender la peticion sin error: %v", err)
	}
	if p.llamadas != 1 || f.llamadas != 1 {
		t.Fatalf("el error HTTP debio derivar al respaldo; hay primario=%d respaldo=%d", p.llamadas, f.llamadas)
	}

	if _, err := c.Translate("es", "hola"); err != nil {
		t.Fatalf("durante el cooldown el respaldo responde sin error: %v", err)
	}
	if p.llamadas != 1 || f.llamadas != 2 {
		t.Fatalf("el cooldown vigente debe enviar todo al respaldo; hay primario=%d respaldo=%d", p.llamadas, f.llamadas)
	}
}

func TestCooldownNoSeActivaPorTimeoutDeRed(t *testing.T) {
	p := nuevoFalso("primario", func(llamada int) (string, error) {
		if llamada == 1 {
			return "", errorRed{}
		}
		return "traducido", nil
	})
	f := nuevoFalso("respaldo", nil)
	c := NuevoCooldown(p, f, 2, time.Hour, time.Hour)

	if _, err := c.Translate("es", "hola"); err == nil {
		t.Fatal("se esperaba propagar el timeout de red")
	}
	if f.llamadas != 0 {
		t.Fatalf("un timeout de red no debe derivar al respaldo; respaldo=%d", f.llamadas)
	}

	if _, err := c.Translate("es", "hola"); err != nil {
		t.Fatalf("la siguiente peticion debe volver al primario: %v", err)
	}
	if p.llamadas != 2 {
		t.Fatalf("sin cooldown activado la segunda peticion va al primario; primario=%d", p.llamadas)
	}
}

func TestCooldownExpiraYVuelveAlPrimario(t *testing.T) {
	p := nuevoFalso("primario", nil)
	f := nuevoFalso("respaldo", nil)
	c := NuevoCooldown(p, f, 2, time.Hour, 50*time.Millisecond)

	if _, err := c.Translate("ja", "a"); err != nil {
		t.Fatalf("primera: %v", err)
	}
	if _, err := c.Translate("ja", "b"); err != nil {
		t.Fatalf("disparo por limite: %v", err)
	}
	time.Sleep(70 * time.Millisecond)

	if _, err := c.Translate("ja", "c"); err != nil {
		t.Fatalf("tras expirar el cooldown: %v", err)
	}
	if p.llamadas != 2 || f.llamadas != 1 {
		t.Fatalf("tras expirar debe atender el primario; hay primario=%d respaldo=%d", p.llamadas, f.llamadas)
	}
	if obtenido := c.LastName(); obtenido != "primario" {
		t.Fatalf("LastName = %q, se esperaba %q", obtenido, "primario")
	}
}

func TestNewConstruyeLaCadena(t *testing.T) {
	t.Run("lista vacia usa solo google", func(t *testing.T) {
		tr, err := New(Options{})
		if err != nil {
			t.Fatalf("error inesperado: %v", err)
		}
		if _, ok := tr.(*Google); !ok {
			t.Fatalf("con lista vacia se esperaba Google directo, se obtuvo %T", tr)
		}
	})

	t.Run("un unico servicio se devuelve directo", func(t *testing.T) {
		tr, err := New(Options{Services: []string{ServiceDeepL}, DeepLToken: "token"})
		if err != nil {
			t.Fatalf("error inesperado: %v", err)
		}
		if _, ok := tr.(*DeepL); !ok {
			t.Fatalf("con un solo servicio se esperaba DeepL directo, se obtuvo %T", tr)
		}
	})

	t.Run("cadena de dos servicios queda protegida con cooldown", func(t *testing.T) {
		tr, err := New(Options{Services: []string{ServiceGoogle, ServiceDeepL}, DeepLToken: "token",
			CooldownLimit: 10, CooldownWindow: 5 * time.Minute, CooldownPeriod: 15 * time.Minute})
		if err != nil {
			t.Fatalf("error inesperado: %v", err)
		}
		c, ok := tr.(*Cooldown)
		if !ok {
			t.Fatalf("se esperaba *Cooldown, se obtuvo %T", tr)
		}
		if c.Name() != ServiceGoogle || c.primary.Name() != ServiceGoogle || c.fallback.Name() != ServiceDeepL {
			t.Fatalf("cadena incorrecta: principal=%q respaldo=%q", c.primary.Name(), c.fallback.Name())
		}
	})

	t.Run("cadena google + googlecloud", func(t *testing.T) {
		tr, err := New(Options{Services: []string{ServiceGoogle, ServiceGoogleCloud},
			GoogleCloudAPIKey: "clave",
			CooldownLimit:     10, CooldownWindow: 5 * time.Minute, CooldownPeriod: 15 * time.Minute})
		if err != nil {
			t.Fatalf("error inesperado: %v", err)
		}
		c, ok := tr.(*Cooldown)
		if !ok {
			t.Fatalf("se esperaba *Cooldown, se obtuvo %T", tr)
		}
		gc, ok := c.fallback.(*GoogleCloud)
		if !ok || gc.Name() != ServiceGoogleCloud {
			t.Fatalf("respaldo incorrecto: %T", c.fallback)
		}
	})

	t.Run("servicio desconocido", func(t *testing.T) {
		if _, err := New(Options{Services: []string{"bing"}}); err == nil || !strings.Contains(err.Error(), "desconocido") {
			t.Fatalf("se esperaba error de servicio desconocido, se obtuvo: %v", err)
		}
	})

	t.Run("servicio duplicado", func(t *testing.T) {
		if _, err := New(Options{Services: []string{ServiceGoogle, ServiceGoogle}}); err == nil || !strings.Contains(err.Error(), "duplicado") {
			t.Fatalf("se esperaba error de duplicado, se obtuvo: %v", err)
		}
	})

	t.Run("deepl en la cadena sin token", func(t *testing.T) {
		_, err := New(Options{Services: []string{ServiceGoogle, ServiceDeepL}})
		if err == nil || !strings.Contains(err.Error(), "DEEPL_TOKEN") {
			t.Fatalf("se esperaba error nombrando DEEPL_TOKEN, se obtuvo: %v", err)
		}
	})

	t.Run("googlecloud en la cadena sin api key", func(t *testing.T) {
		_, err := New(Options{Services: []string{ServiceGoogle, ServiceGoogleCloud}})
		if err == nil || !strings.Contains(err.Error(), "GOOGLE_CLOUD_API_KEY") {
			t.Fatalf("se esperaba error nombrando GOOGLE_CLOUD_API_KEY, se obtuvo: %v", err)
		}
	})
}
