package lmsensorsexporter

import (
	"strings"
	"testing"

	"github.com/mdlayher/lmsensors"
)

func TestFanCollector(t *testing.T) {
	tests := []struct {
		name    string
		devices []*lmsensors.Device
		labels  SensorLabels
		match   []string
		noMatch []string
	}{
		{
			name: "no devices",
			match: []string{
				`go_goroutines`,
			},
			noMatch: []string{
				`lmsensors_fan_alarm`,
				`lmsensors_fan_rpm`,
			},
		},
		{
			name: "one device, one sensor, no label",
			devices: []*lmsensors.Device{{
				Name: "it8728-00",
				Sensors: []lmsensors.Sensor{
					&lmsensors.FanSensor{
						Name:  "fan1",
						Input: 1000,
					},
				},
			}},
			match: []string{
				`lmsensors_fan_alarm{details="",device="it8728-00",sensor="fan1"} 0`,
				`lmsensors_fan_rpm{details="",device="it8728-00",sensor="fan1"} 1000`,
			},
		},
		{
			name: "two devices, multiple sensors with resolved details labels",
			devices: []*lmsensors.Device{
				{
					Name: "it8728-00",
					Sensors: []lmsensors.Sensor{
						&lmsensors.FanSensor{
							Name:  "fan1",
							Input: 1010,
						},
						&lmsensors.FanSensor{
							Name:  "fan2",
							Input: 0,
							Alarm: true,
						},
					},
				},
				{
					Name: "it8728-01",
					Sensors: []lmsensors.Sensor{
						&lmsensors.FanSensor{
							Name:  "fan1",
							Input: 998,
						},
						&lmsensors.IntrusionSensor{},
					},
				},
			},
			labels: SensorLabels{
				"it8728-00": {
					"fan1": "CPU_FAN1",
					"fan2": "CHA_FAN1/WP",
				},
			},
			match: []string{
				`lmsensors_fan_alarm{details="CPU_FAN1",device="it8728-00",sensor="fan1"} 0`,
				`lmsensors_fan_alarm{details="CHA_FAN1/WP",device="it8728-00",sensor="fan2"} 1`,
				`lmsensors_fan_alarm{details="",device="it8728-01",sensor="fan1"} 0`,
				`lmsensors_fan_rpm{details="CPU_FAN1",device="it8728-00",sensor="fan1"} 1010`,
				`lmsensors_fan_rpm{details="CHA_FAN1/WP",device="it8728-00",sensor="fan2"} 0`,
				`lmsensors_fan_rpm{details="",device="it8728-01",sensor="fan1"} 998`,
			},
			noMatch: []string{
				`lmsensors_intrusion_alarm`,
			},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			out := testCollector(t, NewFanCollectorWithLabels(tt.devices, tt.labels))

			for _, m := range tt.match {
				if !strings.Contains(out, m) {
					t.Fatalf("output did not contain expected metric:\n- want: %s\n- output:\n%s", m, out)
				}
			}

			for _, nm := range tt.noMatch {
				if strings.Contains(out, nm) {
					t.Fatalf("output contained unexpected metric:\n- unwanted: %s", nm)
				}
			}
		})
	}
}
