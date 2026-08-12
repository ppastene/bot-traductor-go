package translator

import (
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"time"
)

const googleTranslateURL = "https://translate.googleapis.com/translate_a/single"

var googleClient = &http.Client{Timeout: 5 * time.Second}

// Google implementa Translator usando el endpoint no oficial de Google Translate.
type Google struct{}

func (g *Google) Name() string { return ServiceGoogle }

func (g *Google) Translate(targetLang, text string) (string, error) {
	params := url.Values{}
	params.Set("client", "gtx")
	params.Set("sl", "auto")
	params.Set("tl", targetLang)
	params.Set("dt", "t")
	params.Set("q", text)

	req, err := http.NewRequest(http.MethodGet, googleTranslateURL+"?"+params.Encode(), nil)
	if err != nil {
		return "", fmt.Errorf("creando request a Google Translate: %w", err)
	}

	resp, err := googleClient.Do(req)
	if err != nil {
		return "", err
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		body, _ := io.ReadAll(io.LimitReader(resp.Body, 2048))
		return "", &HTTPError{StatusCode: resp.StatusCode, Body: strings.TrimSpace(string(body))}
	}

	body, err := io.ReadAll(resp.Body)
	if err != nil {
		return "", fmt.Errorf("leyendo respuesta de Google Translate: %w", err)
	}

	var raiz []json.RawMessage
	if err := json.Unmarshal(body, &raiz); err != nil {
		return "", fmt.Errorf("respuesta invalida de Google Translate: %w", err)
	}
	if len(raiz) == 0 {
		return "", fmt.Errorf("Google Translate devolvio una respuesta vacia")
	}

	var segmentos []json.RawMessage
	if err := json.Unmarshal(raiz[0], &segmentos); err != nil {
		return "", fmt.Errorf("respuesta invalida de Google Translate: %w", err)
	}

	var traducido strings.Builder
	for _, segmento := range segmentos {
		var partes []json.RawMessage
		if err := json.Unmarshal(segmento, &partes); err != nil || len(partes) == 0 {
			continue
		}
		var fragmento string
		if err := json.Unmarshal(partes[0], &fragmento); err == nil {
			traducido.WriteString(fragmento)
		}
	}

	resultado := traducido.String()
	if strings.TrimSpace(resultado) == "" {
		return "", fmt.Errorf("Google Translate devolvio una traduccion vacia")
	}

	return resultado, nil
}
