package translator

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestGoogleCloudTraduce(t *testing.T) {
	var cuerpo, clave string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		clave = r.URL.Query().Get("key")
		_ = r.ParseForm()
		cuerpo = r.PostForm.Encode()
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"data":{"translations":[{"detectedSourceLanguage":"es","translatedText":"こんにちは"}]}}`))
	}))
	defer srv.Close()

	g := &GoogleCloud{key: "clave-prueba", baseURL: srv.URL}
	traduccion, err := g.Translate("ja", "hello")
	if err != nil {
		t.Fatalf("error inesperado: %v", err)
	}
	if traduccion != "こんにちは" {
		t.Fatalf("traduccion = %q, se esperaba %q", traduccion, "こんにちは")
	}
	if clave != "clave-prueba" {
		t.Fatalf("la API key no viajo en la query; key=%q", clave)
	}
	for _, esperado := range []string{"q=hello", "target=ja", "format=text"} {
		if !strings.Contains(cuerpo, esperado) {
			t.Fatalf("el cuerpo del formulario no contiene %q: %s", esperado, cuerpo)
		}
	}
}

func TestGoogleCloudErrorHTTP(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		http.Error(w, `{"error":{"code":403,"message":"PERMISSION_DENIED"}}`, http.StatusForbidden)
	}))
	defer srv.Close()

	g := &GoogleCloud{key: "clave-prueba", baseURL: srv.URL}
	_, err := g.Translate("ja", "hello")

	var httpErr *HTTPError
	if err == nil || !asHTTPError(err, &httpErr) || httpErr.StatusCode != http.StatusForbidden {
		t.Fatalf("se esperaba HTTPError 403, se obtuvo: %v", err)
	}
}

func TestGoogleCloudTraduccionVacia(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		_, _ = w.Write([]byte(`{"data":{"translations":[]}}`))
	}))
	defer srv.Close()

	g := &GoogleCloud{key: "clave-prueba", baseURL: srv.URL}
	if _, err := g.Translate("ja", "hello"); err == nil || !strings.Contains(err.Error(), "vacia") {
		t.Fatalf("se esperaba error de traduccion vacia, se obtuvo: %v", err)
	}
}

func asHTTPError(err error, objetivo **HTTPError) bool {
	e, ok := err.(*HTTPError)
	if ok {
		*objetivo = e
	}
	return ok
}
