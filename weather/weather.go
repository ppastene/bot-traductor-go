package weather

import (
	"encoding/json"
	"fmt"
	"io"
	"log/slog"
	"math"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"
)

const (
	geocodingURL = "https://geocoding-api.open-meteo.com/v1/search"
	forecastURL  = "https://api.open-meteo.com/v1/forecast"
)

var (
	geocodingClient = &http.Client{Timeout: 5 * time.Second}
	forecastClient  = &http.Client{Timeout: 10 * time.Second}
)

// HTTPError representa una respuesta de error HTTP de Open-Meteo.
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

// City representa una ciudad devuelta por el geocoding.
type City struct {
	ID          int64
	Name        string
	Latitude    float64
	Longitude   float64
	Country     string
	CountryID   int64
	FeatureCode string
	Admin1      string
	Admin2      string
	Admin3      string
	CreatedAt   time.Time
}

// Current representa las condiciones actuales del pronostico.
type Current struct {
	Temperature2M       float64
	ApparentTemperature float64
	RelativeHumidity2M  float64
	DewPoint2M          *float64
	Precipitation       float64
	WeatherCode         int
	SurfacePressure     float64
	WindSpeed10M        float64
	WindDirection10M    float64
	WindGusts10M        float64
	CloudCover          *float64
	Visibility          *float64
	UVIndex             *float64
}

// Daily representa los datos diarios del pronostico.
type Daily struct {
	Temperature2MMax []float64
	Temperature2MMin []float64
	PrecipitationSum []float64
	SunshineDuration []float64
}

// Forecast agrupa los datos del pronostico actual y diario.
type Forecast struct {
	Current *Current
	Daily   *Daily
}

type wmo struct {
	Emoji string
	Desc  string
}

var wmoCodes = map[int]wmo{
	0:  {"☀️", "Despejado"},
	1:  {"🌤️", "Mayormente despejado"},
	2:  {"⛅", "Parcialmente nublado"},
	3:  {"☁️", "Nublado"},
	45: {"🌫️", "Niebla"},
	48: {"🌫️", "Niebla con escarcha"},
	51: {"🌦️", "Llovizna ligera"},
	53: {"🌦️", "Llovizna moderada"},
	55: {"🌧️", "Llovizna intensa"},
	61: {"🌧️", "Lluvia ligera"},
	63: {"🌧️", "Lluvia moderada"},
	65: {"🌧️", "Lluvia intensa"},
	71: {"🌨️", "Nevada ligera"},
	73: {"🌨️", "Nevada moderada"},
	75: {"❄️", "Nevada intensa"},
	77: {"🌨️", "Granizo fino"},
	80: {"🌦️", "Chubascos ligeros"},
	81: {"🌧️", "Chubascos moderados"},
	82: {"⛈️", "Chubascos intensos"},
	85: {"🌨️", "Chubascos de nieve"},
	86: {"❄️", "Chubascos de nieve intensos"},
	95: {"⛈️", "Tormenta electrica"},
	96: {"⛈️", "Tormenta con granizo"},
	99: {"⛈️", "Tormenta con granizo intenso"},
}

func describirViento(kmh float64) string {
	switch {
	case kmh < 1:
		return "Calma"
	case kmh < 6:
		return "Ventolina"
	case kmh < 20:
		return "Brisa ligera"
	case kmh < 40:
		return "Brisa moderada"
	case kmh < 62:
		return "Viento fuerte"
	case kmh < 75:
		return "Temporal"
	default:
		return "Huracan"
	}
}

func direccionViento(grados float64) string {
	puntos := []string{"N", "NE", "E", "SE", "S", "SO", "O", "NO"}
	return puntos[int(math.Round(grados/45))%8]
}

func uvDescripcion(uv float64) string {
	switch {
	case uv <= 2:
		return "Bajo"
	case uv <= 5:
		return "Moderado"
	case uv <= 7:
		return "Alto"
	case uv <= 10:
		return "Muy alto"
	default:
		return "Extremo"
	}
}

var reemplazosAcentos = strings.NewReplacer(
	"á", "a", "é", "e", "í", "i", "ó", "o", "ú", "u",
	"Á", "a", "É", "e", "Í", "i", "Ó", "o", "Ú", "u",
	"ü", "u", "Ü", "u",
	"Ñ", "n", "ñ", "n",
	"Ō", "o", "ō", "o",
)

func limpiarTexto(s string) string {
	return strings.TrimSpace(strings.ToLower(reemplazosAcentos.Replace(s)))
}

func filtroCiudad(c *City, nombre string, filtros []string) bool {
	if !strings.Contains(limpiarTexto(c.Name), limpiarTexto(nombre)) {
		return false
	}
	for _, filtro := range filtros {
		norm := limpiarTexto(filtro)
		if !strings.Contains(limpiarTexto(c.Country), norm) &&
			!strings.Contains(limpiarTexto(c.Admin1), norm) &&
			!strings.Contains(limpiarTexto(c.Admin2), norm) &&
			!strings.Contains(limpiarTexto(c.Admin3), norm) {
			return false
		}
	}
	return true
}

type geocodingResult struct {
	ID          int64   `json:"id"`
	Name        string  `json:"name"`
	Latitude    float64 `json:"latitude"`
	Longitude   float64 `json:"longitude"`
	Country     string  `json:"country"`
	CountryID   int64   `json:"country_id"`
	FeatureCode string  `json:"feature_code"`
	Admin1      string  `json:"admin1"`
	Admin2      string  `json:"admin2"`
	Admin3      string  `json:"admin3"`
}

type geocodingResponse struct {
	Results []geocodingResult `json:"results"`
}

// ObtenerCiudad busca coordenadas para una ciudad. Primero revisa el cache
// (con expiracion deslizante) y si no hay coincidencias consulta la API.
func ObtenerCiudad(nombreCiudad string, filtros []string) ([]*City, error) {
	slog.Info("Capa Ciudad: Solicitando coordenadas", "ciudad", nombreCiudad)

	ciudades := cacheCiudades.Find(nombreCiudad, filtros)
	if len(ciudades) > 0 {
		return ciudades, nil
	}

	params := url.Values{}
	params.Set("name", limpiarTexto(nombreCiudad))
	params.Set("count", "10")
	params.Set("language", "es")

	req, err := http.NewRequest(http.MethodGet, geocodingURL+"?"+params.Encode(), nil)
	if err != nil {
		return nil, fmt.Errorf("creando request de geocoding: %w", err)
	}

	resp, err := geocodingClient.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		body, _ := io.ReadAll(io.LimitReader(resp.Body, 2048))
		return nil, &HTTPError{StatusCode: resp.StatusCode, Body: strings.TrimSpace(string(body))}
	}

	body, err := io.ReadAll(resp.Body)
	if err != nil {
		return nil, fmt.Errorf("leyendo respuesta de geocoding: %w", err)
	}

	var parsed geocodingResponse
	if err := json.Unmarshal(body, &parsed); err != nil {
		return nil, fmt.Errorf("respuesta invalida de geocoding: %w", err)
	}
	if len(parsed.Results) == 0 {
		return nil, nil
	}

	for _, r := range parsed.Results {
		// Se descartan entradas sin pais y entradas que representan al pais completo
		if r.Country == "" && r.CountryID == 0 {
			continue
		}
		if r.CountryID != 0 && r.CountryID == r.ID {
			continue
		}
		if r.Latitude == 0 && r.Longitude == 0 {
			continue
		}

		ciudad := &City{
			ID:          r.ID,
			Name:        r.Name,
			Latitude:    r.Latitude,
			Longitude:   r.Longitude,
			Country:     r.Country,
			CountryID:   r.CountryID,
			FeatureCode: r.FeatureCode,
			Admin1:      r.Admin1,
			Admin2:      r.Admin2,
			Admin3:      r.Admin3,
		}

		// Se agrega al cache (o se renueva su timestamp) por su ID
		cacheCiudades.Upsert(ciudad)

		if filtroCiudad(ciudad, nombreCiudad, filtros) {
			ciudades = append(ciudades, ciudad)
		}
	}

	// Si hay mas de un resultado, se priorizan entidades PPL (ciudades/pueblos)
	if len(ciudades) > 1 {
		var conPPL []*City
		for _, c := range ciudades {
			codigo := c.FeatureCode
			if codigo == "" {
				codigo = "PPL"
			}
			if strings.Contains(codigo, "PPL") {
				conPPL = append(conPPL, c)
			}
		}
		ciudades = conPPL
	}

	return ciudades, nil
}

type forecastCurrent struct {
	Temperature2M       float64  `json:"temperature_2m"`
	ApparentTemperature float64  `json:"apparent_temperature"`
	RelativeHumidity2M  float64  `json:"relative_humidity_2m"`
	DewPoint2M          *float64 `json:"dew_point_2m"`
	Precipitation       float64  `json:"precipitation"`
	WeatherCode         int      `json:"weather_code"`
	SurfacePressure     float64  `json:"surface_pressure"`
	WindSpeed10M        float64  `json:"wind_speed_10m"`
	WindDirection10M    float64  `json:"wind_direction_10m"`
	WindGusts10M        float64  `json:"wind_gusts_10m"`
	CloudCover          *float64 `json:"cloud_cover"`
	Visibility          *float64 `json:"visibility"`
	UVIndex             *float64 `json:"uv_index"`
}

type forecastDaily struct {
	Temperature2MMax []float64 `json:"temperature_2m_max"`
	Temperature2MMin []float64 `json:"temperature_2m_min"`
	PrecipitationSum []float64 `json:"precipitation_sum"`
	SunshineDuration []float64 `json:"sunshine_duration"`
}

type forecastResponse struct {
	Current forecastCurrent `json:"current"`
	Daily   forecastDaily   `json:"daily"`
}

// ObtenerClima consulta el pronostico actual y diario para unas coordenadas.
func ObtenerClima(latitude, longitude float64) (*Forecast, error) {
	params := url.Values{}
	params.Set("latitude", strconv.FormatFloat(latitude, 'f', -1, 64))
	params.Set("longitude", strconv.FormatFloat(longitude, 'f', -1, 64))
	params.Set("current", "temperature_2m,apparent_temperature,relative_humidity_2m,dew_point_2m,precipitation,weather_code,surface_pressure,wind_speed_10m,wind_direction_10m,wind_gusts_10m,cloud_cover,visibility,uv_index")
	params.Set("daily", "temperature_2m_max,temperature_2m_min,precipitation_sum,sunshine_duration")
	params.Set("timezone", "auto")

	req, err := http.NewRequest(http.MethodGet, forecastURL+"?"+params.Encode(), nil)
	if err != nil {
		return nil, fmt.Errorf("creando request de pronostico: %w", err)
	}

	resp, err := forecastClient.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		body, _ := io.ReadAll(io.LimitReader(resp.Body, 2048))
		return nil, &HTTPError{StatusCode: resp.StatusCode, Body: strings.TrimSpace(string(body))}
	}

	body, err := io.ReadAll(resp.Body)
	if err != nil {
		return nil, fmt.Errorf("leyendo respuesta de pronostico: %w", err)
	}

	var parsed forecastResponse
	if err := json.Unmarshal(body, &parsed); err != nil {
		return nil, fmt.Errorf("respuesta invalida de pronostico: %w", err)
	}

	return &Forecast{
		Current: &Current{
			Temperature2M:       parsed.Current.Temperature2M,
			ApparentTemperature: parsed.Current.ApparentTemperature,
			RelativeHumidity2M:  parsed.Current.RelativeHumidity2M,
			DewPoint2M:          parsed.Current.DewPoint2M,
			Precipitation:       parsed.Current.Precipitation,
			WeatherCode:         parsed.Current.WeatherCode,
			SurfacePressure:     parsed.Current.SurfacePressure,
			WindSpeed10M:        parsed.Current.WindSpeed10M,
			WindDirection10M:    parsed.Current.WindDirection10M,
			WindGusts10M:        parsed.Current.WindGusts10M,
			CloudCover:          parsed.Current.CloudCover,
			Visibility:          parsed.Current.Visibility,
			UVIndex:             parsed.Current.UVIndex,
		},
		Daily: &Daily{
			Temperature2MMax: parsed.Daily.Temperature2MMax,
			Temperature2MMin: parsed.Daily.Temperature2MMin,
			PrecipitationSum: parsed.Daily.PrecipitationSum,
			SunshineDuration: parsed.Daily.SunshineDuration,
		},
	}, nil
}

// FormatoClima genera el mensaje formateado del clima.
func FormatoClima(nombre string, current *Current, daily *Daily) string {
	emoji, estado := "🌡️", "Desconocido"
	if w, ok := wmoCodes[current.WeatherCode]; ok {
		emoji, estado = w.Emoji, w.Desc
	}

	dirTexto := direccionViento(current.WindDirection10M)
	vientoDesc := describirViento(current.WindSpeed10M)

	var tempMax, tempMin, lluviaD float64
	if len(daily.Temperature2MMax) > 0 {
		tempMax = daily.Temperature2MMax[0]
	}
	if len(daily.Temperature2MMin) > 0 {
		tempMin = daily.Temperature2MMin[0]
	}
	if len(daily.PrecipitationSum) > 0 {
		lluviaD = daily.PrecipitationSum[0]
	}

	var solHoras *float64
	if len(daily.SunshineDuration) > 0 {
		h := math.Round(daily.SunshineDuration[0]/3600*10) / 10
		solHoras = &h
	}

	lineas := []string{
		fmt.Sprintf("**🌍 %s**", nombre),
		fmt.Sprintf("%s **%s**", emoji, estado),
		"",
		fmt.Sprintf("🌡️ **Temperatura:** %v°C  (sensación %v°C)", current.Temperature2M, current.ApparentTemperature),
		fmt.Sprintf("🔺 Máx: %v°C  🔻 Mín: %v°C", tempMax, tempMin),
		"",
		fmt.Sprintf("💧 **Humedad:** %v%%", current.RelativeHumidity2M),
	}
	if current.DewPoint2M != nil {
		lineas = append(lineas, fmt.Sprintf("🌫️ **Punto de rocío:** %v°C", *current.DewPoint2M))
	}
	lineas = append(lineas,
		"",
		fmt.Sprintf("💨 **Viento:** %v km/h (%s) — %s", current.WindSpeed10M, dirTexto, vientoDesc),
		fmt.Sprintf("🌬️ **Racha máx:** %v km/h", current.WindGusts10M),
		"",
		fmt.Sprintf("🌧️ **Precipitación actual:** %v mm", current.Precipitation),
		fmt.Sprintf("🗓️ **Precipitación hoy:** %v mm", lluviaD),
		"",
		fmt.Sprintf("🔵 **Presión:** %d hPa", int(math.Round(current.SurfacePressure))),
	)
	if current.CloudCover != nil {
		lineas = append(lineas, fmt.Sprintf("☁️ **Nubosidad:** %v%%", *current.CloudCover))
	}
	if current.Visibility != nil {
		lineas = append(lineas, fmt.Sprintf("👁️ **Visibilidad:** %.1f km", *current.Visibility/1000))
	}
	if current.UVIndex != nil {
		lineas = append(lineas, fmt.Sprintf("🔆 **Índice UV:** %v (%s)", *current.UVIndex, uvDescripcion(*current.UVIndex)))
	}
	if solHoras != nil {
		lineas = append(lineas, fmt.Sprintf("🌞 **Horas de sol hoy:** %v h", *solHoras))
	}

	return strings.Join(lineas, "\n")
}
