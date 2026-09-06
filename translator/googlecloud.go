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

const googleCloudTranslateURL = "https://translation.googleapis.com/language/translate/v2"

var googleCloudClient = &http.Client{Timeout: 10 * time.Second}

// GoogleCloud implementa Translator usando la API oficial de Google Cloud
// Translation (Basic v2), autenticada con una API key.
type GoogleCloud struct {
	key string
	// baseURL inyectable para pruebas; por defecto googleCloudTranslateURL.
	baseURL string
}

// NuevoGoogleCloud crea el cliente del endpoint oficial con la API key dada.
func NuevoGoogleCloud(key string) *GoogleCloud {
	return &GoogleCloud{key: key, baseURL: googleCloudTranslateURL}
}

func (g *GoogleCloud) Name() string { return ServiceGoogleCloud }

func (g *GoogleCloud) Translate(targetLang, text string) (string, error) {
	form := url.Values{}
	form.Set("q", text)
	form.Set("target", targetLang)
	form.Set("format", "text")

	req, err := http.NewRequest(http.MethodPost,
		g.baseURL+"?key="+url.QueryEscape(g.key),
		strings.NewReader(form.Encode()))
	if err != nil {
		return "", fmt.Errorf("creando request a Google Cloud Translation: %w", err)
	}
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")

	resp, err := googleCloudClient.Do(req)
	if err != nil {
		return "", err
	}
	defer resp.Body.Close()

	body, err := io.ReadAll(resp.Body)
	if err != nil {
		return "", fmt.Errorf("leyendo respuesta de Google Cloud Translation: %w", err)
	}

	if resp.StatusCode != http.StatusOK {
		return "", &HTTPError{StatusCode: resp.StatusCode, Body: strings.TrimSpace(string(body))}
	}

	var parsed struct {
		Data struct {
			Translations []struct {
				DetectedSourceLanguage string `json:"detectedSourceLanguage"`
				TranslatedText         string `json:"translatedText"`
			} `json:"translations"`
		} `json:"data"`
	}
	if err := json.Unmarshal(body, &parsed); err != nil {
		return "", fmt.Errorf("respuesta invalida de Google Cloud Translation: %w", err)
	}
	if len(parsed.Data.Translations) == 0 || strings.TrimSpace(parsed.Data.Translations[0].TranslatedText) == "" {
		return "", fmt.Errorf("Google Cloud Translation devolvio una traduccion vacia")
	}

	return parsed.Data.Translations[0].TranslatedText, nil
}
