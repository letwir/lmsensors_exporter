package lmsensorsexporter

import (
	"github.com/prometheus/client_golang/prometheus"
)

// PowerChannel represents a single hwmon power channel read from sysfs.
type PowerChannel struct {
	Name       string
	Input      float64
	HasInput   bool
	Average    float64
	HasAverage bool
	Cap        float64
	HasCap     bool
}

// PowerDevice groups all power channels belonging to one hwmon device.
type PowerDevice struct {
	Name     string
	Channels []PowerChannel
}

// A PowerCollector is a Prometheus collector for Linux hwmon power channels.
type PowerCollector struct {
	Watts        *prometheus.Desc
	AverageWatts *prometheus.Desc
	CapWatts     *prometheus.Desc

	devices []PowerDevice
	labels  SensorLabels
}

var _ prometheus.Collector = &PowerCollector{}

// NewPowerCollector creates a new PowerCollector with optional resolved sensor labels.
func NewPowerCollector(devices []PowerDevice, sensorLabels SensorLabels) *PowerCollector {
	const (
		subsystem = "power"
	)

	var (
		labels = []string{"device", "sensor", "details"}
	)

	return &PowerCollector{
		devices: devices,
		labels:  sensorLabels,

		Watts: prometheus.NewDesc(
			prometheus.BuildFQName(namespace, subsystem, "watts"),
			"Current instantaneous power detected by sensor in Watts.",
			labels,
			nil,
		),

		AverageWatts: prometheus.NewDesc(
			prometheus.BuildFQName(namespace, subsystem, "average_watts"),
			"Current average power detected by sensor in Watts.",
			labels,
			nil,
		),

		CapWatts: prometheus.NewDesc(
			prometheus.BuildFQName(namespace, subsystem, "cap_watts"),
			"Current power cap limit configured on sensor in Watts.",
			labels,
			nil,
		),
	}
}

// Describe sends the descriptors of each metric over to the provided channel.
func (c *PowerCollector) Describe(ch chan<- *prometheus.Desc) {
	ds := []*prometheus.Desc{
		c.Watts,
		c.AverageWatts,
		c.CapWatts,
	}

	for _, d := range ds {
		ch <- d
	}
}

// Collect sends the metric values for each power channel to Prometheus.
func (c *PowerCollector) Collect(ch chan<- prometheus.Metric) {
	for _, d := range c.devices {
		for _, p := range d.Channels {
			labels := []string{
				d.Name,
				p.Name,
				c.labels.Lookup(d.Name, p.Name),
			}

			if p.HasInput {
				ch <- prometheus.MustNewConstMetric(
					c.Watts,
					prometheus.GaugeValue,
					p.Input,
					labels...,
				)
			}

			if p.HasAverage {
				ch <- prometheus.MustNewConstMetric(
					c.AverageWatts,
					prometheus.GaugeValue,
					p.Average,
					labels...,
				)
			}

			if p.HasCap {
				ch <- prometheus.MustNewConstMetric(
					c.CapWatts,
					prometheus.GaugeValue,
					p.Cap,
					labels...,
				)
			}
		}
	}
}
