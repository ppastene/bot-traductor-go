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

const deepLTranslateURL = "https://api-free.deepl.com/v2/translate"

var deepLClient = &http.Client{Timeout: 10 * time.Second}

// DeepL implementa Translator usando la API oficial de DeepL.
type DeepL struct {
	token string
}

func (d *DeepL) Name() string { return ServiceDeepL }

func (d *DeepL) Translate(targetLang, text string) (string, error) {
	form := url.Values{}
	form.Set("auth_key", d.token)
	form.Set("target_lang", targetLang)
	form.Set("text", text)

	req, err := http.NewRequest(http.MethodPost, deepLTranslateURL, strings.NewReader(form.Encode()))
	if err != nil {
		return "", fmt.Errorf("creando request a DeepL: %w", err)
	}
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")

	resp, err := deepLClient.Do(req)
	if err != nil {
		return "", err
	}
	defer resp.Body.Close()

	body, err := io.ReadAll(resp.Body)
	if err != nil {
		return "", fmt.Errorf("leyendo respuesta de DeepL: %w", err)
	}

	if resp.StatusCode != http.StatusOK {
		return "", &HTTPError{StatusCode: resp.StatusCode, Body: strings.TrimSpace(string(body))}
	}

	var parsed struct {
		Translations []struct {
			DetectedSourceLanguage string `json:"detected_source_language"`
			Text                   string `json:"text"`
		} `json:"translations"`
	}
	if err := json.Unmarshal(body, &parsed); err != nil {
		return "", fmt.Errorf("respuesta invalida de DeepL: %w", err)
	}
	if len(parsed.Translations) == 0 || strings.TrimSpace(parsed.Translations[0].Text) == "" {
		return "", fmt.Errorf("DeepL devolvio una traduccion vacia")
	}

	return parsed.Translations[0].Text, nil
}
