package lmsensorsexporter

import (
	"github.com/prometheus/client_golang/prometheus"
)

// A PWMCollector is a Prometheus collector for Linux hwmon PWM channels.
type PWMCollector struct {
	Percent *prometheus.Desc
	Raw     *prometheus.Desc
	Enable  *prometheus.Desc
	Mode    *prometheus.Desc

	devices []PWMDevice
	config  sensorConfig
	labels  SensorLabels
}

var _ prometheus.Collector = &PWMCollector{}

// NewPWMCollector creates a new PWMCollector with optional resolved sensor labels.
func NewPWMCollector(devices []PWMDevice, sensorLabels SensorLabels) *PWMCollector {
	const (
		subsystem = "pwm"
	)

	var (
		labels = []string{"device", "sensor", "details"}
	)

	return &PWMCollector{
		devices: devices,
		labels:  sensorLabels,

		Percent: prometheus.NewDesc(
			prometheus.BuildFQName(namespace, subsystem, "percent"),
			"Current PWM duty cycle percentage (raw * 100 / 255).",
			labels,
			nil,
		),

		Raw: prometheus.NewDesc(
			prometheus.BuildFQName(namespace, subsystem, "raw"),
			"Current raw PWM duty cycle value (0 - 255).",
			labels,
			nil,
		),

		Enable: prometheus.NewDesc(
			prometheus.BuildFQName(namespace, subsystem, "enable"),
			"Current PWM control mode (0 - disabled/full speed, 1 - manual, 2+ - automatic).",
			labels,
			nil,
		),

		Mode: prometheus.NewDesc(
			prometheus.BuildFQName(namespace, subsystem, "mode"),
			"Current PWM output type (0 - DC, 1 - PWM).",
			labels,
			nil,
		),
	}
}

// Describe sends the descriptors of each metric over to the provided channel.
func (c *PWMCollector) Describe(ch chan<- *prometheus.Desc) {
	ds := []*prometheus.Desc{
		c.Percent,
		c.Raw,
		c.Enable,
		c.Mode,
	}

	for _, d := range ds {
		ch <- d
	}
}

// Collect sends the metric values for each PWM channel to Prometheus.
func (c *PWMCollector) Collect(ch chan<- prometheus.Metric) {
	for _, d := range c.devices {
		for _, p := range d.Channels {
			if c.config.ignored(d.Name, p.Name) {
				continue
			}
			labels := []string{
				d.Name,
				p.Name,
				c.labels.Lookup(d.Name, p.Name),
			}

			ch <- prometheus.MustNewConstMetric(
				c.Percent,
				prometheus.GaugeValue,
				float64(p.Raw)*100.0/255.0,
				labels...,
			)

			ch <- prometheus.MustNewConstMetric(
				c.Raw,
				prometheus.GaugeValue,
				float64(p.Raw),
				labels...,
			)

			if p.HasEnable {
				ch <- prometheus.MustNewConstMetric(
					c.Enable,
					prometheus.GaugeValue,
					float64(p.Enable),
					labels...,
				)
			}

			if p.HasMode {
				ch <- prometheus.MustNewConstMetric(
					c.Mode,
					prometheus.GaugeValue,
					float64(p.Mode),
					labels...,
				)
			}
		}
	}
}
