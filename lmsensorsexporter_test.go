package lmsensorsexporter

import (
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/mdlayher/lmsensors"

	"github.com/prometheus/client_golang/prometheus"
	"github.com/prometheus/client_golang/prometheus/promhttp"
)

func testCollector(t *testing.T, collector prometheus.Collector) string {
	t.Helper()

	if err := prometheus.Register(collector); err != nil {
		t.Fatalf("failed to register Prometheus collector: %v", err)
	}
	defer prometheus.Unregister(collector)

	promServer := httptest.NewServer(promhttp.Handler())
	defer promServer.Close()

	resp, err := http.Get(promServer.URL)
	if err != nil {
		t.Fatalf("failed to GET data from prometheus: %v", err)
	}
	defer resp.Body.Close()

	buf, err := io.ReadAll(resp.Body)
	if err != nil {
		t.Fatalf("failed to read server response: %v", err)
	}

	return string(buf)
}

type runtimeSample struct {
	value   float64
	details string
}

func gatherRuntime(t *testing.T, devices []*lmsensors.Device, rt *hwmonRuntime) map[string]runtimeSample {
	t.Helper()
	registry := prometheus.NewPedanticRegistry()
	for _, collector := range collectorsForRuntime(devices, rt) {
		if err := registry.Register(collector); err != nil {
			t.Fatal(err)
		}
	}
	families, err := registry.Gather()
	if err != nil {
		t.Fatal(err)
	}
	out := make(map[string]runtimeSample)
	for _, family := range families {
		for _, metric := range family.Metric {
			labels := make(map[string]string)
			for _, pair := range metric.Label {
				labels[pair.GetName()] = pair.GetValue()
			}
			out[family.GetName()+"/"+labels["device"]+"/"+labels["sensor"]] = runtimeSample{metric.GetGauge().GetValue(), labels["details"]}
		}
	}
	return out
}

func TestRuntimeComputeAndIgnore(t *testing.T) {
	root := t.TempDir()
	hwmon := filepath.Join(root, "hwmon0")
	if err := os.MkdirAll(hwmon, 0o755); err != nil {
		t.Fatal(err)
	}
	for name, value := range map[string]string{
		"name": "board", "in0_label": "kernel", "temp1_label": "kernel temp",
		"pwm1": "127", "pwm1_enable": "2", "pwm1_mode": "1",
		"pwm2": "255", "pwm2_enable": "1", "pwm2_mode": "0",
		"power1_input": "1250000", "power1_average": "2500000", "power1_cap": "3750000",
		"power2_input": "1000000", "power2_average": "2000000", "power2_cap": "3000000",
		"freq1_input": "123", "freq2_input": "456",
	} {
		if err := os.WriteFile(filepath.Join(hwmon, name), []byte(value), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	conf := `chip "board-*"
label in0 "base"
compute in0 @ * 2, @ / 2
compute curr1 @ * 2, @ / 2
compute temp1 @ + 0.25, @ - 0.25
compute fan1 @ / 2, @ * 2
compute power1 @ * 2 + 0.125, @
compute freq1 @ / 2, @
compute pwm1 @ * 100, @
compute intrusion0 @ * 100, @
ignore in1
ignore curr2
ignore temp2
ignore fan2
ignore intrusion1
ignore pwm2
ignore power2
ignore freq2
chip "board-00"
label in0 "configured"
compute in0 @ * 3, ignored write expression
chip "other-*"
ignore in0
compute fan1 @ * 100, @
`
	rules, err := parseSensorsConf(strings.NewReader(conf))
	if err != nil {
		t.Fatal(err)
	}
	rt, err := scanHwmonRuntime(root, rules)
	if err != nil {
		t.Fatal(err)
	}
	devices := []*lmsensors.Device{{Name: "board-00", Sensors: []lmsensors.Sensor{
		&lmsensors.VoltageSensor{Name: "in0", Input: 1.25, Alarm: true},
		&lmsensors.VoltageSensor{Name: "in1", Input: 10, Alarm: true},
		&lmsensors.VoltageSensor{Name: "in10", Input: 7},
		&lmsensors.CurrentSensor{Name: "curr1", Input: 1.125, Alarm: true},
		&lmsensors.CurrentSensor{Name: "curr2", Input: 10, Alarm: true},
		&lmsensors.TemperatureSensor{Name: "temp1", Input: 12.5, Alarm: true},
		&lmsensors.TemperatureSensor{Name: "temp2", Input: 10, Alarm: true},
		&lmsensors.FanSensor{Name: "fan1", Input: 1001, Alarm: true},
		&lmsensors.FanSensor{Name: "fan2", Input: 1000, Alarm: true},
		&lmsensors.IntrusionSensor{Name: "intrusion0", Alarm: true},
		&lmsensors.IntrusionSensor{Name: "intrusion1", Alarm: true},
	}}}
	want := map[string]float64{
		"voltage_volts/in0": 3.75, "voltage_alarm/in0": 1, "voltage_volts/in10": 7, "voltage_alarm/in10": 0,
		"current_amperes/curr1": 2.25, "current_alarm/curr1": 1,
		"temperature_degrees_celsius/temp1": 12.75, "temperature_alarm/temp1": 1,
		"fan_rpm/fan1": 500.5, "fan_alarm/fan1": 1, "intrusion_alarm/intrusion0": 1,
		"power_watts/power1": 2.625, "power_average_watts/power1": 5.125, "power_cap_watts/power1": 7.625,
		"frequency_hertz/freq1": 61.5,
		"pwm_raw/pwm1":          127, "pwm_percent/pwm1": float64(127) * 100 / 255, "pwm_enable/pwm1": 2, "pwm_mode/pwm1": 1,
	}
	for scrape := 0; scrape < 2; scrape++ {
		got := gatherRuntime(t, devices, rt)
		if len(got) != len(want) {
			t.Fatalf("unexpected metrics: %+v", got)
		}
		for key, value := range want {
			parts := strings.SplitN(key, "/", 2)
			sample, ok := got["lmsensors_"+parts[0]+"/board-00/"+parts[1]]
			if !ok || sample.value != value {
				t.Errorf("%s = %+v (present %v), want %g", key, sample, ok, value)
			}
		}
		if got["lmsensors_voltage_volts/board-00/in0"].details != "configured" {
			t.Fatal("configured label lost")
		}
		if got["lmsensors_temperature_degrees_celsius/board-00/temp1"].details != "kernel temp" {
			t.Fatal("kernel label lost")
		}
	}
	if devices[0].Sensors[0].(*lmsensors.VoltageSensor).Input != 1.25 {
		t.Fatal("compute mutated scanner reading")
	}
}

func TestRuntimeInvalidComputeDoesNotFallback(t *testing.T) {
	for _, expression := range []string{"@ *", "@ / 0", "`(-1)", "^1000", ""} {
		t.Run(expression, func(t *testing.T) {
			rules, err := parseSensorsConf(strings.NewReader("chip \"board-*\"\ncompute in0 " + expression + ", @\n"))
			if err != nil {
				t.Fatal(err)
			}
			_, features := resolveChipConfig(rules, []string{"board-00"})
			devices := []*lmsensors.Device{{Name: "board-00", Sensors: []lmsensors.Sensor{
				&lmsensors.VoltageSensor{Name: "in0", Input: 1.25, Alarm: true},
				&lmsensors.VoltageSensor{Name: "in1", Input: 2},
			}}}
			got := gatherRuntime(t, devices, &hwmonRuntime{Config: sensorConfig{"board-00": features}})
			if _, ok := got["lmsensors_voltage_volts/board-00/in0"]; ok {
				t.Fatal("invalid computation fell back to raw")
			}
			if got["lmsensors_voltage_alarm/board-00/in0"].value != 1 || got["lmsensors_voltage_volts/board-00/in1"].value != 2 || len(got) != 3 {
				t.Fatalf("unrelated measurement/alarm changed: %+v", got)
			}
		})
	}
}
