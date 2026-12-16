package lmsensorsexporter

import (
	"strings"
	"testing"
)

func TestPowerCollector(t *testing.T) {
	devices := []PowerDevice{
		{
			Name: "zenpower-00",
			Channels: []PowerChannel{
				{
					Name:     "power1",
					Input:    15.225993,
					HasInput: true,
				},
			},
		},
		{
			Name: "amdgpu-00",
			Channels: []PowerChannel{
				{
					Name:       "power1",
					Input:      27.531,
					HasInput:   true,
					Average:    17.596,
					HasAverage: true,
					Cap:        65.0,
					HasCap:     true,
				},
			},
		},
	}

	labels := SensorLabels{
		"zenpower-00": {"power1": "SVI2_P_Core"},
		"amdgpu-00":   {"power1": "PPT"},
	}

	out := testCollector(t, NewPowerCollector(devices, labels))

	want := []string{
		`lmsensors_power_watts{details="SVI2_P_Core",device="zenpower-00",sensor="power1"} 15.225993`,
		`lmsensors_power_watts{details="PPT",device="amdgpu-00",sensor="power1"} 27.531`,
		`lmsensors_power_average_watts{details="PPT",device="amdgpu-00",sensor="power1"} 17.596`,
		`lmsensors_power_cap_watts{details="PPT",device="amdgpu-00",sensor="power1"} 65`,
	}
	for _, m := range want {
		if !strings.Contains(out, m) {
			t.Fatalf("missing expected power metric:\n- want: %s\n- output:\n%s", m, out)
		}
	}

	unwanted := []string{
		`lmsensors_power_average_watts{details="SVI2_P_Core"`,
		`lmsensors_power_cap_watts{details="SVI2_P_Core"`,
	}
	for _, nm := range unwanted {
		if strings.Contains(out, nm) {
			t.Fatalf("unexpected optional power metric emitted: %s", nm)
		}
	}
}

func TestFrequencyCollector(t *testing.T) {
	devices := []FrequencyDevice{
		{
			Name: "amdgpu-00",
			Channels: []FrequencyChannel{
				{
					Name:  "freq1",
					Hertz: 800000000,
				},
			},
		},
	}

	labels := SensorLabels{
		"amdgpu-00": {"freq1": "sclk"},
	}

	out := testCollector(t, NewFrequencyCollector(devices, labels))
	want := `lmsensors_frequency_hertz{details="sclk",device="amdgpu-00",sensor="freq1"} 8e+08`
	if !strings.Contains(out, want) {
		t.Fatalf("missing expected frequency metric:\n- want: %s\n- output:\n%s", want, out)
	}
}
