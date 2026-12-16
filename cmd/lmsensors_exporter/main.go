// Command lmsensors_exporter provides a Prometheus exporter for lmsensors
// sensor metrics.
package main

import (
	"flag"
	"log"
	"net/http"

	lmsensorsexporter "github.com/letwir/lmsensors_exporter"
	"github.com/mdlayher/lmsensors"
	"github.com/prometheus/client_golang/prometheus"
	"github.com/prometheus/client_golang/prometheus/promhttp"
)

var (
	telemetryAddr = flag.String("telemetry.addr", ":9165", "address for lmsensors exporter")
	metricsPath   = flag.String("telemetry.path", "/metrics", "URL path for surfacing collected metrics")
	sensorsConfig = flag.String("sensors.config", "/etc/sensors3.conf", "path to main libsensors configuration file")
	sensorsDir    = flag.String("sensors.config-dir", "/etc/sensors.d", "path to libsensors drop-in configuration directory")
	sysfsHwmon    = flag.String("sysfs.hwmon", "/sys/class/hwmon", "path to sysfs hwmon directory")
)

func main() {
	flag.Parse()

	opts := lmsensorsexporter.Options{
		ConfigFile:     *sensorsConfig,
		ConfigDir:      *sensorsDir,
		SysfsHwmonPath: *sysfsHwmon,
	}
	prometheus.MustRegister(lmsensorsexporter.NewWithOptions(lmsensors.New(), opts))

	http.Handle(*metricsPath, promhttp.Handler())
	http.HandleFunc("/", func(w http.ResponseWriter, r *http.Request) {
		http.Redirect(w, r, *metricsPath, http.StatusMovedPermanently)
	})

	log.Printf("starting lmsensors exporter on %q", *telemetryAddr)

	if err := http.ListenAndServe(*telemetryAddr, nil); err != nil {
		log.Fatalf("cannot start lmsensors exporter: %s", err)
	}
}
