package weather

import (
	"log/slog"
	"sync"
	"time"
)

const (
	TTLCiudades = 24 * time.Hour
)

// CityCache es una cache en memoria de ciudades con expiracion deslizante.
type CityCache struct {
	mu     sync.Mutex
	ttl    time.Duration
	cities map[int64]*City
}

var cacheCiudades = &CityCache{
	ttl:    TTLCiudades,
	cities: make(map[int64]*City),
}

// Find devuelve las ciudades que cumplen la busqueda, renovando su TTL
// (Sliding Expiration).
func (c *CityCache) Find(nombre string, filtros []string) []*City {
	c.mu.Lock()
	defer c.mu.Unlock()

	ahora := time.Now()
	var ciudades []*City
	for _, ciudad := range c.cities {
		if !filtroCiudad(ciudad, nombre, filtros) {
			continue
		}
		ciudad.CreatedAt = ahora
		copia := *ciudad
		ciudades = append(ciudades, &copia)
	}
	return ciudades
}

// Upsert agrega una ciudad al cache por su ID o renueva su timestamp si ya existe.
func (c *CityCache) Upsert(ciudad *City) {
	c.mu.Lock()
	defer c.mu.Unlock()

	ahora := time.Now()
	if existente, ok := c.cities[ciudad.ID]; ok {
		existente.CreatedAt = ahora
		return
	}
	ciudad.CreatedAt = ahora
	c.cities[ciudad.ID] = ciudad
}

// Cleanup elimina las ciudades inactivas (TTL vencido) y devuelve cuantas borro.
func (c *CityCache) Cleanup(ahora time.Time) int {
	c.mu.Lock()
	defer c.mu.Unlock()

	eliminados := 0
	for id, ciudad := range c.cities {
		if ahora.Sub(ciudad.CreatedAt) > c.ttl {
			delete(c.cities, id)
			eliminados++
		}
	}
	return eliminados
}

// Len devuelve la cantidad de ciudades en cache.
func (c *CityCache) Len() int {
	c.mu.Lock()
	defer c.mu.Unlock()
	return len(c.cities)
}

// StartCacheCleaner inicia una goroutine que limpia el cache periodicamente.
func StartCacheCleaner(intervalo time.Duration, logger *slog.Logger) {
	go func() {
		ticker := time.NewTicker(intervalo)
		defer ticker.Stop()
		for range ticker.C {
			eliminados := cacheCiudades.Cleanup(time.Now())
			if eliminados > 0 {
				logger.Info("Limpieza de cache: Se eliminaron registros inactivos del cache de ciudades", "eliminados", eliminados)
			}
		}
	}()
}
