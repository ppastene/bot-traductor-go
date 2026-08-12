package stats

import (
	"fmt"
	"strings"
	"time"

	"github.com/shirou/gopsutil/v4/cpu"
	"github.com/shirou/gopsutil/v4/sensors"
	"github.com/shirou/gopsutil/v4/load"
	"github.com/shirou/gopsutil/v4/mem"
)

var startTime = time.Now()

// ObtenerBotStats genera el reporte de estado del bot (uptime, CPU, RAM, load).
func ObtenerBotStats() string {
	uptimeSeconds := int(time.Since(startTime).Seconds())

	dias := uptimeSeconds / 86400
	horasResiduo := uptimeSeconds % 86400
	h := horasResiduo / 3600
	m := (horasResiduo % 3600) / 60
	s := horasResiduo % 60

	uptimeStr := fmt.Sprintf("%dh %dm %ds", h, m, s)
	if dias > 0 {
		uptimeStr = fmt.Sprintf("%dd %dh %dm", dias, h, m)
	}

	cpuPercent := float64(0)
	if pcts, err := cpu.Percent(time.Second, false); err == nil && len(pcts) > 0 {
		cpuPercent = pcts[0]
	}

	tempCPU := "No disponible"
	if temps, err := sensors.SensorsTemperatures(); err == nil {
		for _, t := range temps {
			if strings.Contains(t.SensorKey, "cpu_thermal") {
				tempCPU = fmt.Sprintf("%v°C (cpu_thermal)", t.Temperature)
				break
			}
		}
		if tempCPU == "No disponible" {
			for _, t := range temps {
				tempCPU = fmt.Sprintf("%v°C (%s)", t.Temperature, t.SensorKey)
				break
			}
		}
	}

	ramUso := "0 MB"
	ramTotal := "0 MB"
	ramPercent := float64(0)
	if vm, err := mem.VirtualMemory(); err == nil {
		ramUso = formatearBytes(vm.Used)
		ramTotal = formatearBytes(vm.Total)
		ramPercent = vm.UsedPercent
	}

	loadText := "No disponible"
	if avg, err := load.Avg(); err == nil {
		loadText = fmt.Sprintf("%.2f (1m)", avg.Load1)
	}

	return fmt.Sprintf(
		"📊 **Estado del bot:**\n"+
			"⏱️ Uptime: %s\n"+
			"🧠 CPU: %.1f%%\n"+
			"🌡️ Temp CPU: %s\n"+
			"💾 Uso de RAM: %.1f%% (%s) | RAM Total: %s \n"+
			"📈 Load: %s",
		uptimeStr, cpuPercent, tempCPU, ramPercent, ramUso, ramTotal, loadText,
	)
}

func formatearBytes(b uint64) string {
	const (
		gb = 1 << 30
		mb = 1 << 20
	)
	if b < gb {
		return fmt.Sprintf("%.1f MB", float64(b)/float64(mb))
	}
	return fmt.Sprintf("%.2f GB", float64(b)/float64(gb))
}
