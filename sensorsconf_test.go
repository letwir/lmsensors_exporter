package lmsensorsexporter

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/mdlayher/lmsensors"
)

func TestParseSensorsConfAndMatching(t *testing.T) {
	conf := `
# Global default
chip "w83627ehf-*" "nct6796-*" \
     "nct6798-*"
    label in0 "Vcore"
    label in2 "AVCC" # trailing comment
    label temp1 "System #1 Temp"

chip "nct6798-isa-0290"
    label fan2 "CPU_FAN1"
    label pwm2 "CPU_FAN1 PWM"
    label temp1 "M/B Temp"
    set in0_max 1.8
`
	rules, err := parseSensorsConf(strings.NewReader(conf))
	if err != nil {
		t.Fatalf("parseSensorsConf failed: %v", err)
	}

	got := resolveChipLabels(rules, []string{"nct6798-00", "nct6798", "nct6798-isa-0290"})
	want := map[string]string{
		"in0":   "Vcore",
		"in2":   "AVCC",
		"fan2":  "CPU_FAN1",
		"pwm2":  "CPU_FAN1 PWM",
		"temp1": "M/B Temp",
	}
	for k, v := range want {
		if got[k] != v {
			t.Fatalf("label[%q] = %q, want %q", k, got[k], v)
		}
	}
}

func TestFormatCanonicalChipName(t *testing.T) {
	tests := []struct {
		prefix, subsys, devBase, want string
	}{
		{"nct6798", "platform", "nct6775.656", "nct6798-isa-0290"},
		{"k10temp", "pci", "0000:00:18.3", "k10temp-pci-00c3"},
		{"drivetemp", "scsi", "0:0:0:0", "drivetemp-scsi-0-0"},
		{"r8169_0_400:00", "mdio_bus", "r8169-0-400:00", "r8169_0_400:00-mdio-0"},
		{"lm75", "i2c", "1-0048", "lm75-i2c-1-48"},
	}
	for _, tt := range tests {
		if got := formatCanonicalChipName(tt.prefix, tt.subsys, tt.devBase); got != tt.want {
			t.Errorf("formatCanonicalChipName(%q,%q,%q) = %q, want %q",
				tt.prefix, tt.subsys, tt.devBase, got, tt.want)
		}
	}

	acpitzCands := buildChipCandidates(t.TempDir(), "acpitz", "acpitz-00")
	foundAcpi := false
	for _, c := range acpitzCands {
		if c == "acpitz-acpi-0" {
			foundAcpi = true
			break
		}
	}
	if !foundAcpi {
		t.Fatalf("buildChipCandidates for acpitz missing acpitz-acpi-0: %v", acpitzCands)
	}
}

func TestScanHwmonRuntimeAndLabelPrecedence(t *testing.T) {
	root := t.TempDir()
	hwmonDir := filepath.Join(root, "hwmon0")
	if err := os.MkdirAll(hwmonDir, 0o755); err != nil {
		t.Fatal(err)
	}

	files := map[string]string{
		"name":           "nct6798\n",
		"temp1_label":    "SYSTIN\n",
		"temp8_label":    "SMBUSMASTER 0\n",
		"fan2_label":     "KERNEL_FAN2\n",
		"pwm2":           "127\n",
		"pwm2_enable":    "5\n",
		"pwm2_mode":      "1\n",
		"pwm10":          "255\n",
		"power1_label":   "PPT\n",
		"power1_input":   "27531000\n",
		"power1_average": "17596000\n",
		"freq1_label":    "sclk\n",
		"freq1_input":    "800000000\n",
	}
	for name, content := range files {
		if err := os.WriteFile(filepath.Join(hwmonDir, name), []byte(content), 0o644); err != nil {
			t.Fatal(err)
		}
	}

	confFile := filepath.Join(root, "sensors3.conf")
	if err := os.WriteFile(confFile, []byte(`
chip "nct6798-*"
    label temp1 "Base MB"
    label in0 "Vcore"
`), 0o644); err != nil {
		t.Fatal(err)
	}

	confDir := filepath.Join(root, "sensors.d")
	if err := os.MkdirAll(confDir, 0o755); err != nil {
		t.Fatal(err)
	}
	// Hidden file must be ignored.
	if err := os.WriteFile(filepath.Join(confDir, ".placeholder"), []byte(`chip "nct6798-*"`+"\n"+`label in0 "BAD"`), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(confDir, "10-board.conf"), []byte(`
chip "nct6798-*"
    label temp1 "M/B Temp"
    label fan2 "CPU_FAN1"
    label pwm2 "CPU_FAN1 PWM"
`), 0o644); err != nil {
		t.Fatal(err)
	}

	rules, err := loadSensorsConfRules(confFile, confDir)
	if err != nil {
		t.Fatalf("loadSensorsConfRules: %v", err)
	}

	rt, err := scanHwmonRuntime(root, rules)
	if err != nil {
		t.Fatalf("scanHwmonRuntime: %v", err)
	}
	labels := rt.Labels
	pwms := rt.PWMDevices

	if got := labels.Lookup("nct6798-00", "in0"); got != "Vcore" {
		t.Fatalf("in0 label = %q, want Vcore", got)
	}
	if got := labels.Lookup("nct6798-00", "temp1"); got != "M/B Temp" {
		t.Fatalf("temp1 label = %q, want M/B Temp (override over sensors3.conf & sysfs)", got)
	}
	if got := labels.Lookup("nct6798-00", "temp8"); got != "SMBUSMASTER 0" {
		t.Fatalf("temp8 label = %q, want SMBUSMASTER 0 (preserved from sysfs)", got)
	}
	if got := labels.Lookup("nct6798-00", "fan2"); got != "CPU_FAN1" {
		t.Fatalf("fan2 label = %q, want CPU_FAN1 (override over sysfs)", got)
	}
	if got := labels.Lookup("nct6798-00", "pwm2"); got != "CPU_FAN1 PWM" {
		t.Fatalf("pwm2 label = %q, want CPU_FAN1 PWM", got)
	}

	if len(pwms) != 1 || len(pwms[0].Channels) != 2 {
		t.Fatalf("unexpected pwm scan result: %+v", pwms)
	}
	if pwms[0].Channels[0].Name != "pwm2" || pwms[0].Channels[0].Raw != 127 || pwms[0].Channels[0].Enable != 5 {
		t.Fatalf("unexpected pwm2 channel: %+v", pwms[0].Channels[0])
	}
	if pwms[0].Channels[1].Name != "pwm10" || pwms[0].Channels[1].Raw != 255 {
		t.Fatalf("unexpected pwm10 channel: %+v", pwms[0].Channels[1])
	}

	if len(rt.PowerDevices) != 1 || len(rt.PowerDevices[0].Channels) != 1 {
		t.Fatalf("unexpected power scan result: %+v", rt.PowerDevices)
	}
	pc := rt.PowerDevices[0].Channels[0]
	if pc.Name != "power1" || !pc.HasInput || pc.Input != 27.531 || !pc.HasAverage || pc.Average != 17.596 {
		t.Fatalf("unexpected power1 channel: %+v", pc)
	}
	if labels.Lookup("nct6798-00", "power1") != "PPT" {
		t.Fatalf("power1 label = %q, want PPT", labels.Lookup("nct6798-00", "power1"))
	}

	if len(rt.FrequencyDevices) != 1 || len(rt.FrequencyDevices[0].Channels) != 1 {
		t.Fatalf("unexpected frequency scan result: %+v", rt.FrequencyDevices)
	}
	fc := rt.FrequencyDevices[0].Channels[0]
	if fc.Name != "freq1" || fc.Hertz != 800000000 {
		t.Fatalf("unexpected freq1 channel: %+v", fc)
	}
	if labels.Lookup("nct6798-00", "freq1") != "sclk" {
		t.Fatalf("freq1 label = %q, want sclk", labels.Lookup("nct6798-00", "freq1"))
	}

	// Verify applySensorLabels enriches Voltage/Temperature/Current sensors.
	devs := []*lmsensors.Device{
		{
			Name: "nct6798-00",
			Sensors: []lmsensors.Sensor{
				&lmsensors.VoltageSensor{Name: "in0", Input: 0.728},
				&lmsensors.TemperatureSensor{Name: "temp1", Label: "SYSTIN", Input: 21.0},
			},
		},
	}
	applySensorLabels(devs, labels)
	if devs[0].Sensors[0].(*lmsensors.VoltageSensor).Label != "Vcore" {
		t.Fatalf("voltage label not applied")
	}
	if devs[0].Sensors[1].(*lmsensors.TemperatureSensor).Label != "M/B Temp" {
		t.Fatalf("temperature label not overridden")
	}
}
