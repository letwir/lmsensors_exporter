// Package lmsensorsexporter provides the Exporter type used in the
// lmsensors_exporter Prometheus exporter.
package lmsensorsexporter

import (
	"log"

	"github.com/mdlayher/lmsensors"
	"github.com/prometheus/client_golang/prometheus"
)

const (
	// namespace is the top-level namespace for this lmsensors exporter.
	namespace = "lmsensors"
)

// Options configures sensors.conf read-side rules and additional hwmon
// collection for Exporter.
type Options struct {
	ConfigFile     string
	ConfigDir      string
	SysfsHwmonPath string
}

// DefaultOptions returns standard Linux paths for libsensors configs and sysfs.
func DefaultOptions() Options {
	return Options{
		ConfigFile:     defaultSensorsConfigFile,
		ConfigDir:      defaultSensorsConfigDir,
		SysfsHwmonPath: defaultSysfsHwmonPath,
	}
}

// An Exporter is a Prometheus exporter for lmsensors metrics.
// It wraps all lmsensors metrics collectors and provides a single global
// exporter which can serve metrics.
//
// It implements the prometheus.Collector interface in order to register
// with Prometheus.
type Exporter struct {
	s    *lmsensors.Scanner
	opts Options
}

var _ prometheus.Collector = &Exporter{}

// New creates a new Exporter which collects metrics using the input Scanner
// and default libsensors label/PWM paths.
func New(s *lmsensors.Scanner) *Exporter {
	return NewWithOptions(s, DefaultOptions())
}

// NewWithOptions creates a new Exporter with custom configuration and sysfs paths.
func NewWithOptions(s *lmsensors.Scanner, opts Options) *Exporter {
	return &Exporter{
		s:    s,
		opts: opts,
	}
}

// Describe sends all the descriptors of the collectors included to
// the provided channel.
func (e *Exporter) Describe(ch chan<- *prometheus.Desc) {
	e.withCollectors(func(cs []prometheus.Collector) {
		for _, c := range cs {
			c.Describe(ch)
		}
	})
}

// Collect sends the collected metrics from each of the collectors to
// prometheus.
func (e *Exporter) Collect(ch chan<- prometheus.Metric) {
	e.withCollectors(func(cs []prometheus.Collector) {
		for _, c := range cs {
			c.Collect(ch)
		}
	})
}

// withCollectors starts an lmsensors device scan and creates a set of prometheus
// collectors, invoking the input closure with the collectors to collect metrics.
func (e *Exporter) withCollectors(fn func(cs []prometheus.Collector)) {
	devices, err := e.s.Scan()
	if err != nil {
		log.Printf("[ERROR] error scanning lmsensors devices: %v", err)
		return
	}

	rules, err := loadSensorsConfRules(e.opts.ConfigFile, e.opts.ConfigDir)
	if err != nil {
		log.Printf("[WARN] error reading sensors config: %v", err)
	}

	rt, err := scanHwmonRuntime(e.opts.SysfsHwmonPath, rules)
	if err != nil {
		log.Printf("[WARN] error scanning hwmon runtime metrics: %v", err)
	}

	fn(collectorsForRuntime(devices, rt))
}

func collectorsForRuntime(devices []*lmsensors.Device, rt *hwmonRuntime) []prometheus.Collector {
	applySensorLabels(devices, rt.Labels)
	current := NewCurrentCollector(devices)
	fan := NewFanCollectorWithLabels(devices, rt.Labels)
	frequency := NewFrequencyCollector(rt.FrequencyDevices, rt.Labels)
	intrusion := NewIntrusionCollector(devices)
	power := NewPowerCollector(rt.PowerDevices, rt.Labels)
	pwm := NewPWMCollector(rt.PWMDevices, rt.Labels)
	temperature := NewTemperatureCollector(devices)
	voltage := NewVoltageCollector(devices)
	current.config = rt.Config
	fan.config = rt.Config
	frequency.config = rt.Config
	intrusion.config = rt.Config
	power.config = rt.Config
	pwm.config = rt.Config
	temperature.config = rt.Config
	voltage.config = rt.Config
	return []prometheus.Collector{current, fan, frequency, intrusion, power, pwm, temperature, voltage}
}

func applySensorLabels(devices []*lmsensors.Device, labels SensorLabels) {
	if len(labels) == 0 {
		return
	}
	for _, d := range devices {
		for _, s := range d.Sensors {
			switch sensor := s.(type) {
			case *lmsensors.CurrentSensor:
				if lbl := labels.Lookup(d.Name, sensor.Name); lbl != "" {
					sensor.Label = lbl
				}
			case *lmsensors.TemperatureSensor:
				if lbl := labels.Lookup(d.Name, sensor.Name); lbl != "" {
					sensor.Label = lbl
				}
			case *lmsensors.VoltageSensor:
				if lbl := labels.Lookup(d.Name, sensor.Name); lbl != "" {
					sensor.Label = lbl
				}
			}
		}
	}
}

// boolFloat64 converts a boolean into a float64 with a value of 1.0 if true, and
// 0.0 if false.
func boolFloat64(b bool) float64 {
	if !b {
		return 0.0
	}

	return 1.0
}
