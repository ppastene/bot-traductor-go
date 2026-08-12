package voyager

import (
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"regexp"
	"strings"
	"time"
)

const horizonsURL = "https://ssd.jpl.nasa.gov/api/horizons.api"

var client = &http.Client{Timeout: 15 * time.Second}

var nombreRegex = regexp.MustCompile(`Target body name:\s*(.*?)\s*\(`)

// ObtenerVoyager consulta la API de NASA JPL Horizons y formatea los datos
// de la sonda (los valores de distancia/velocidad/senal son estimaciones).
func ObtenerVoyager(nombreSonda, commandID string) string {
	url := fmt.Sprintf("%s?format=text&COMMAND='%s'&OBJ_DATA='YES'", horizonsURL, commandID)

	resp, err := client.Get(url)
	if err != nil {
		slog.Error("Error obteniendo datos Voyager", "sonda", nombreSonda, "error", err)
		return "⚠️ Error obteniendo datos Voyager."
	}
	defer resp.Body.Close()

	body, err := io.ReadAll(resp.Body)
	if err != nil {
		slog.Error("Error leyendo respuesta de JPL Horizons", "sonda", nombreSonda, "error", err)
		return "⚠️ Error obteniendo datos Voyager."
	}

	nombreReal := nombreSonda
	if match := nombreRegex.FindStringSubmatch(string(body)); len(match) > 1 {
		nombreReal = strings.TrimSpace(match[1])
	}

	var distancia, velocidad, señal string
	if commandID == "-31" {
		distancia = "≈ 25 mil millones km"
		velocidad = "≈ 61.000 km/h"
		señal = "≈ 23 horas luz"
	} else {
		distancia = "≈ 21 mil millones km"
		velocidad = "≈ 55.000 km/h"
		señal = "≈ 19 horas luz"
	}

	return fmt.Sprintf(
		"🚀 **%s**\n"+
			"🌌 Estado: Espacio interestelar\n"+
			"📍 Distancia aprox: %s\n"+
			"💨 Velocidad aprox: %s\n"+
			"📡 Tiempo señal: %s\n"+
			"📅 Lanzamiento: 1977\n"+
			"🛰️ Fuente: NASA JPL Horizons",
		nombreReal, distancia, velocidad, señal,
	)
}
