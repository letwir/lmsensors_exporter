package lmsensorsexporter

import (
	"github.com/prometheus/client_golang/prometheus"
)

// FrequencyChannel represents a single hwmon frequency channel read from sysfs.
type FrequencyChannel struct {
	Name  string
	Hertz float64
}

// FrequencyDevice groups all frequency channels belonging to one hwmon device.
type FrequencyDevice struct {
	Name     string
	Channels []FrequencyChannel
}

// A FrequencyCollector is a Prometheus collector for Linux hwmon frequency channels.
type FrequencyCollector struct {
	Hertz *prometheus.Desc

	devices []FrequencyDevice
	config  sensorConfig
	labels  SensorLabels
}

var _ prometheus.Collector = &FrequencyCollector{}

// NewFrequencyCollector creates a new FrequencyCollector with optional resolved sensor labels.
func NewFrequencyCollector(devices []FrequencyDevice, sensorLabels SensorLabels) *FrequencyCollector {
	const (
		subsystem = "frequency"
	)

	var (
		labels = []string{"device", "sensor", "details"}
	)

	return &FrequencyCollector{
		devices: devices,
		labels:  sensorLabels,

		Hertz: prometheus.NewDesc(
			prometheus.BuildFQName(namespace, subsystem, "hertz"),
			"Current frequency detected by sensor in Hertz.",
			labels,
			nil,
		),
	}
}

// Describe sends the descriptors of each metric over to the provided channel.
func (c *FrequencyCollector) Describe(ch chan<- *prometheus.Desc) {
	ch <- c.Hertz
}

// Collect sends the metric values for each frequency channel to Prometheus.
func (c *FrequencyCollector) Collect(ch chan<- prometheus.Metric) {
	for _, d := range c.devices {
		for _, f := range d.Channels {
			if c.config.ignored(d.Name, f.Name) {
				continue
			}
			labels := []string{
				d.Name,
				f.Name,
				c.labels.Lookup(d.Name, f.Name),
			}

			c.config.measurement(ch, c.Hertz, d.Name, f.Name, f.Hertz, labels...)
		}
	}
}
