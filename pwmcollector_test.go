package lmsensorsexporter

import (
	"strings"
	"testing"
)

func TestPWMCollector(t *testing.T) {
	devices := []PWMDevice{
		{
			Name: "nct6798-00",
			Channels: []PWMChannel{
				{
					Name:      "pwm1",
					Raw:       77,
					Enable:    1,
					HasEnable: true,
					Mode:      1,
					HasMode:   true,
				},
				{
					Name:      "pwm2",
					Raw:       127,
					Enable:    5,
					HasEnable: true,
					Mode:      1,
					HasMode:   true,
				},
				{
					Name: "pwm3",
					Raw:  255,
				},
			},
		},
	}

	labels := SensorLabels{
		"nct6798-00": {
			"pwm2": "CPU_FAN1 PWM",
		},
	}

	out := testCollector(t, NewPWMCollector(devices, labels))

	want := []string{
		`lmsensors_pwm_percent{details="",device="nct6798-00",sensor="pwm1"} 30.19607843137255`,
		`lmsensors_pwm_raw{details="",device="nct6798-00",sensor="pwm1"} 77`,
		`lmsensors_pwm_enable{details="",device="nct6798-00",sensor="pwm1"} 1`,
		`lmsensors_pwm_mode{details="",device="nct6798-00",sensor="pwm1"} 1`,
		`lmsensors_pwm_percent{details="CPU_FAN1 PWM",device="nct6798-00",sensor="pwm2"} 49.80392156862745`,
		`lmsensors_pwm_raw{details="CPU_FAN1 PWM",device="nct6798-00",sensor="pwm2"} 127`,
		`lmsensors_pwm_enable{details="CPU_FAN1 PWM",device="nct6798-00",sensor="pwm2"} 5`,
		`lmsensors_pwm_mode{details="CPU_FAN1 PWM",device="nct6798-00",sensor="pwm2"} 1`,
		`lmsensors_pwm_percent{details="",device="nct6798-00",sensor="pwm3"} 100`,
		`lmsensors_pwm_raw{details="",device="nct6798-00",sensor="pwm3"} 255`,
	}
	for _, m := range want {
		if !strings.Contains(out, m) {
			t.Fatalf("missing expected PWM metric:\n- want: %s\n- output:\n%s", m, out)
		}
	}

	unwanted := []string{
		`lmsensors_pwm_enable{details="",device="nct6798-00",sensor="pwm3"}`,
		`lmsensors_pwm_mode{details="",device="nct6798-00",sensor="pwm3"}`,
	}
	for _, nm := range unwanted {
		if strings.Contains(out, nm) {
			t.Fatalf("unexpected optional PWM metric emitted: %s", nm)
		}
	}
}
