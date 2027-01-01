package lmsensorsexporter

import (
	"bufio"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
)

const (
	defaultSensorsConfigFile = "/etc/sensors3.conf"
	altSensorsConfigFile     = "/etc/sensors.conf"
	defaultSensorsConfigDir  = "/etc/sensors.d"
	defaultSysfsHwmonPath    = "/sys/class/hwmon"
)

// SensorLabels maps device name (e.g. "nct6798-00") -> sensor feature name
// (e.g. "fan2", "pwm2", "in0", "temp1") -> resolved human-readable label.
type SensorLabels map[string]map[string]string

// Lookup returns the resolved label for the given device and sensor, or "".
func (sl SensorLabels) Lookup(device, sensor string) string {
	if sl == nil {
		return ""
	}
	if devMap, ok := sl[device]; ok {
		return devMap[sensor]
	}
	return ""
}

// PWMChannel represents a single hwmon PWM channel read from sysfs.
type PWMChannel struct {
	Name      string
	Raw       int
	Enable    int
	HasEnable bool
	Mode      int
	HasMode   bool
}

// PWMDevice groups all PWM channels belonging to one hwmon device.
type PWMDevice struct {
	Name     string
	Channels []PWMChannel
}

// hwmonRuntime holds all sysfs-derived labels and additional hwmon channel
// readings collected in a single pass over /sys/class/hwmon.
type hwmonRuntime struct {
	Labels           SensorLabels
	PWMDevices       []PWMDevice
	PowerDevices     []PowerDevice
	FrequencyDevices []FrequencyDevice
	Config           sensorConfig
}

type chipRule struct {
	patterns []string
	labels   map[string]string
	features map[string]featureConfig
}

// parseSensorsConf parses read-side chip, label, compute and ignore directives.
// Write expressions and set/bus directives are never executed.
func parseSensorsConf(r io.Reader) ([]chipRule, error) {
	scanner := bufio.NewScanner(r)
	var rules []chipRule
	var current *chipRule

	parseStatement := func(stmt string) {
		stmt = strings.TrimSpace(stmt)
		tokens := tokenizeSensorsLine(stmt)
		if len(tokens) < 2 {
			return
		}

		switch tokens[0] {
		case "chip":
			rules = append(rules, chipRule{
				patterns: append([]string(nil), tokens[1:]...),
				labels:   make(map[string]string),
				features: make(map[string]featureConfig),
			})
			current = &rules[len(rules)-1]
		case "label":
			if current == nil || len(tokens) < 3 {
				return
			}
			current.labels[tokens[1]] = strings.Join(tokens[2:], " ")
		case "ignore":
			if current != nil && len(tokens) == 2 {
				feature := current.features[tokens[1]]
				feature.ignored = true
				current.features[tokens[1]] = feature
			}
		case "compute":
			if current == nil {
				return
			}
			// Unlike labels, expression bytes must not be unquoted or normalized:
			// otherwise invalid syntax could become a different valid expression.
			body := strings.TrimSpace(stmt[len("compute"):])
			read, _, hasWrite := strings.Cut(body[len(tokens[1]):], ",")
			expr := compileCompute(read)
			if !hasWrite {
				expr.err = fmt.Errorf("compute requires read, write expressions")
			}
			feature := current.features[tokens[1]]
			feature.compute = &expr
			current.features[tokens[1]] = feature
		}
	}
	var logical strings.Builder
	for scanner.Scan() {
		line := stripSensorsComment(scanner.Text())
		trimmedRight := strings.TrimRight(line, " \t\r")
		if strings.HasSuffix(trimmedRight, `\`) {
			logical.WriteString(strings.TrimSuffix(trimmedRight, `\`))
			logical.WriteByte(' ')
			continue
		}
		logical.WriteString(line)
		parseStatement(logical.String())
		logical.Reset()
	}
	if err := scanner.Err(); err != nil {
		return nil, err
	}
	// A dangling continuation must not discard a malformed compute override
	// and silently expose the previous rule's value instead.
	if logical.Len() > 0 {
		parseStatement(logical.String())
	}

	return rules, nil
}

// stripSensorsComment removes '#' comments outside of double-quoted strings.
func stripSensorsComment(s string) string {
	inQuote := false
	escaped := false
	for i := 0; i < len(s); i++ {
		c := s[i]
		if escaped {
			escaped = false
			continue
		}
		if c == '\\' && inQuote {
			escaped = true
			continue
		}
		if c == '"' {
			inQuote = !inQuote
			continue
		}
		if c == '#' && !inQuote {
			return s[:i]
		}
	}
	return s
}

// tokenizeSensorsLine splits a logical sensors.conf line into tokens,
// honoring double-quoted strings with backslash escapes.
func tokenizeSensorsLine(s string) []string {
	var tokens []string
	var cur strings.Builder
	inQuote := false
	inToken := false
	escaped := false

	for i := 0; i < len(s); i++ {
		c := s[i]
		if escaped {
			cur.WriteByte(c)
			escaped = false
			inToken = true
			continue
		}
		if inQuote {
			if c == '\\' {
				escaped = true
				continue
			}
			if c == '"' {
				inQuote = false
				continue
			}
			cur.WriteByte(c)
			continue
		}
		switch c {
		case ' ', '\t', '\r', '\n':
			if inToken {
				tokens = append(tokens, cur.String())
				cur.Reset()
				inToken = false
			}
		case '"':
			inQuote = true
			inToken = true
		default:
			cur.WriteByte(c)
			inToken = true
		}
	}
	if inToken {
		tokens = append(tokens, cur.String())
	}
	return tokens
}

// matchChipPattern matches a sensors.conf chip pattern (supporting '*'
// wildcards) against a candidate chip name.
func matchChipPattern(pattern, candidate string) bool {
	pIdx, sIdx := 0, 0
	starIdx, matchIdx := -1, 0

	for sIdx < len(candidate) {
		if pIdx < len(pattern) && pattern[pIdx] == candidate[sIdx] {
			pIdx++
			sIdx++
		} else if pIdx < len(pattern) && pattern[pIdx] == '*' {
			starIdx = pIdx
			matchIdx = sIdx
			pIdx++
		} else if starIdx != -1 {
			pIdx = starIdx + 1
			matchIdx++
			sIdx = matchIdx
		} else {
			return false
		}
	}
	for pIdx < len(pattern) && pattern[pIdx] == '*' {
		pIdx++
	}
	return pIdx == len(pattern)
}

func resolveChipLabels(rules []chipRule, candidates []string) map[string]string {
	labels, _ := resolveChipConfig(rules, candidates)
	return labels
}

func resolveChipConfig(rules []chipRule, candidates []string) (map[string]string, map[string]featureConfig) {
	out := make(map[string]string)
	features := make(map[string]featureConfig)
	for _, rule := range rules {
		matched := false
		for _, pat := range rule.patterns {
			for _, cand := range candidates {
				if matchChipPattern(pat, cand) {
					matched = true
					break
				}
			}
			if matched {
				break
			}
		}
		if !matched {
			continue
		}
		for feat, lbl := range rule.labels {
			out[feat] = lbl
		}
		for name, incoming := range rule.features {
			feature := features[name]
			feature.ignored = feature.ignored || incoming.ignored
			if incoming.compute != nil {
				feature.compute = incoming.compute
			}
			features[name] = feature
		}
	}
	return out, features
}

// loadSensorsConfRules loads libsensors configuration files in standard
// libsensors precedence order: configFile first (falling back to
// /etc/sensors.conf when default /etc/sensors3.conf is absent), followed by
// non-hidden files in configDir sorted lexicographically.
func loadSensorsConfRules(configFile, configDir string) ([]chipRule, error) {
	var all []chipRule

	if configFile != "" {
		rules, err := parseSensorsConfFile(configFile)
		if err != nil {
			if errors.Is(err, os.ErrNotExist) && configFile == defaultSensorsConfigFile {
				rules, err = parseSensorsConfFile(altSensorsConfigFile)
			}
			if err != nil && !errors.Is(err, os.ErrNotExist) {
				return nil, fmt.Errorf("read %s: %w", configFile, err)
			}
		}
		all = append(all, rules...)
	}

	if configDir != "" {
		entries, err := os.ReadDir(configDir)
		if err != nil {
			if errors.Is(err, os.ErrNotExist) {
				return all, nil
			}
			return nil, fmt.Errorf("read dir %s: %w", configDir, err)
		}
		var names []string
		for _, e := range entries {
			if e.IsDir() || strings.HasPrefix(e.Name(), ".") {
				continue
			}
			names = append(names, e.Name())
		}
		sort.Strings(names)

		for _, name := range names {
			p := filepath.Join(configDir, name)
			rules, err := parseSensorsConfFile(p)
			if err != nil {
				if errors.Is(err, os.ErrNotExist) {
					continue
				}
				return nil, fmt.Errorf("read %s: %w", p, err)
			}
			all = append(all, rules...)
		}
	}

	return all, nil
}

func parseSensorsConfFile(path string) ([]chipRule, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	return parseSensorsConf(f)
}

// scanHwmonRuntime scans sysfs hwmon directories to derive canonical chip names,
// sysfs *_label values (including fan/pwm/power/freq labels), and PWM, power,
// and frequency channel readings using the same device naming scheme
// (<name>-<02d>) as mdlayher/lmsensors.
func scanHwmonRuntime(sysfsHwmonPath string, rules []chipRule) (*hwmonRuntime, error) {
	rt := &hwmonRuntime{
		Labels: make(SensorLabels),
		Config: make(sensorConfig),
	}
	if sysfsHwmonPath == "" {
		return rt, nil
	}

	dirs, err := filepath.Glob(filepath.Join(sysfsHwmonPath, "hwmon*"))
	if err != nil {
		return rt, err
	}
	sort.Strings(dirs)

	counts := make(map[string]int)

	for _, dir := range dirs {
		chipPrefix, err := readTrimmedFile(filepath.Join(dir, "name"))
		if err != nil || chipPrefix == "" {
			chipPrefix, err = readTrimmedFile(filepath.Join(dir, "device", "name"))
		}
		if err != nil || chipPrefix == "" {
			continue
		}

		idx := counts[chipPrefix]
		counts[chipPrefix] = idx + 1
		devName := fmt.Sprintf("%s-%02d", chipPrefix, idx)

		candidates := buildChipCandidates(dir, chipPrefix, devName)
		devLabels := make(map[string]string)

		// First populate kernel sysfs *_label files.
		entries, err := os.ReadDir(dir)
		if err != nil {
			continue
		}

		var pwmNums []int
		pwmSet := make(map[int]struct{})
		var powerNums []int
		powerSet := make(map[int]struct{})
		var freqNums []int
		freqSet := make(map[int]struct{})

		for _, e := range entries {
			name := e.Name()
			if strings.HasSuffix(name, "_label") {
				feat := strings.TrimSuffix(name, "_label")
				if v, err := readTrimmedFile(filepath.Join(dir, name)); err == nil && v != "" {
					devLabels[feat] = v
				}
				continue
			}
			if n, ok := parsePWMInputName(name); ok {
				if _, seen := pwmSet[n]; !seen {
					pwmSet[n] = struct{}{}
					pwmNums = append(pwmNums, n)
				}
				continue
			}
			if n, ok := parseIndexedAttrName(name, "power", "_input", "_average", "_cap"); ok {
				if _, seen := powerSet[n]; !seen {
					powerSet[n] = struct{}{}
					powerNums = append(powerNums, n)
				}
				continue
			}
			if n, ok := parseIndexedAttrName(name, "freq", "_input"); ok {
				if _, seen := freqSet[n]; !seen {
					freqSet[n] = struct{}{}
					freqNums = append(freqNums, n)
				}
			}
		}

		// Overlay configured labels from sensors.conf / sensors.d (takes precedence
		// over kernel *_label, matching libsensors sensors_get_label).
		configuredLabels, features := resolveChipConfig(rules, candidates)
		rt.Config[devName] = features
		for feat, lbl := range configuredLabels {
			devLabels[feat] = lbl
		}
		if len(devLabels) > 0 {
			rt.Labels[devName] = devLabels
		}

		if len(pwmNums) > 0 {
			sort.Ints(pwmNums)
			var channels []PWMChannel
			for _, n := range pwmNums {
				chName := fmt.Sprintf("pwm%d", n)
				raw, err := readIntFile(filepath.Join(dir, chName))
				if err != nil {
					continue
				}
				ch := PWMChannel{
					Name: chName,
					Raw:  raw,
				}
				if en, err := readIntFile(filepath.Join(dir, chName+"_enable")); err == nil {
					ch.Enable = en
					ch.HasEnable = true
				}
				if mode, err := readIntFile(filepath.Join(dir, chName+"_mode")); err == nil {
					ch.Mode = mode
					ch.HasMode = true
				}
				channels = append(channels, ch)
			}
			if len(channels) > 0 {
				rt.PWMDevices = append(rt.PWMDevices, PWMDevice{
					Name:     devName,
					Channels: channels,
				})
			}
		}

		if len(powerNums) > 0 {
			sort.Ints(powerNums)
			var channels []PowerChannel
			for _, n := range powerNums {
				chName := fmt.Sprintf("power%d", n)
				ch := PowerChannel{Name: chName}
				if raw, err := readInt64File(filepath.Join(dir, chName+"_input")); err == nil {
					ch.Input = float64(raw) / 1e6
					ch.HasInput = true
				}
				if raw, err := readInt64File(filepath.Join(dir, chName+"_average")); err == nil {
					ch.Average = float64(raw) / 1e6
					ch.HasAverage = true
				}
				if raw, err := readInt64File(filepath.Join(dir, chName+"_cap")); err == nil {
					ch.Cap = float64(raw) / 1e6
					ch.HasCap = true
				}
				if ch.HasInput || ch.HasAverage || ch.HasCap {
					channels = append(channels, ch)
				}
			}
			if len(channels) > 0 {
				rt.PowerDevices = append(rt.PowerDevices, PowerDevice{
					Name:     devName,
					Channels: channels,
				})
			}
		}

		if len(freqNums) > 0 {
			sort.Ints(freqNums)
			var channels []FrequencyChannel
			for _, n := range freqNums {
				chName := fmt.Sprintf("freq%d", n)
				if raw, err := readInt64File(filepath.Join(dir, chName+"_input")); err == nil {
					channels = append(channels, FrequencyChannel{
						Name:  chName,
						Hertz: float64(raw),
					})
				}
			}
			if len(channels) > 0 {
				rt.FrequencyDevices = append(rt.FrequencyDevices, FrequencyDevice{
					Name:     devName,
					Channels: channels,
				})
			}
		}
	}

	return rt, nil
}

func parseIndexedAttrName(name, prefix string, suffixes ...string) (int, bool) {
	if !strings.HasPrefix(name, prefix) {
		return 0, false
	}
	rest := name[len(prefix):]
	for _, suf := range suffixes {
		if strings.HasSuffix(rest, suf) {
			numStr := strings.TrimSuffix(rest, suf)
			if len(numStr) == 0 || numStr[0] < '1' || numStr[0] > '9' {
				return 0, false
			}
			for i := 0; i < len(numStr); i++ {
				if numStr[i] < '0' || numStr[i] > '9' {
					return 0, false
				}
			}
			n, err := strconv.Atoi(numStr)
			if err != nil || n < 1 {
				return 0, false
			}
			return n, true
		}
	}
	return 0, false
}

func parsePWMInputName(name string) (int, bool) {
	if !strings.HasPrefix(name, "pwm") || len(name) <= 3 {
		return 0, false
	}
	suffix := name[3:]
	if suffix[0] < '1' || suffix[0] > '9' {
		return 0, false
	}
	for i := 0; i < len(suffix); i++ {
		if suffix[i] < '0' || suffix[i] > '9' {
			return 0, false
		}
	}
	n, err := strconv.Atoi(suffix)
	if err != nil || n < 1 {
		return 0, false
	}
	return n, true
}

// buildChipCandidates constructs candidate chip identifiers for matching
// sensors.conf `chip "..."` statements, including canonical libsensors format
// (e.g. "nct6798-isa-0290", "k10temp-pci-00c3", "acpitz-acpi-0",
// "mt7921_phy0-pci-0300") as well as the exporter device name ("nct6798-00")
// and bare prefix ("nct6798").
func buildChipCandidates(hwmonDir, prefix, devName string) []string {
	cands := []string{devName, prefix}

	if prefix == "acpitz" {
		cands = append(cands, "acpitz-acpi-0")
	}

	devPath, err := filepath.EvalSymlinks(filepath.Join(hwmonDir, "device"))
	if err != nil {
		// Some thermal_zone hwmon nodes (e.g. acpitz) have no device symlink.
		if realHwmon, rErr := filepath.EvalSymlinks(hwmonDir); rErr == nil {
			devPath = filepath.Dir(realHwmon)
		} else {
			cands = append(cands, fmt.Sprintf("%s-virtual-0", prefix))
			return cands
		}
	}

	// Walk up parent directories (e.g. ieee80211/phy0 -> pci/0000:03:00.0)
	// matching libsensors lib/sysfs.c device classification.
	cur := devPath
	for depth := 0; depth < 4 && cur != "" && cur != "/" && cur != "."; depth++ {
		devBase := filepath.Base(cur)
		subsys := ""
		if subPath, err := filepath.EvalSymlinks(filepath.Join(cur, "subsystem")); err == nil {
			subsys = filepath.Base(subPath)
		}
		if canonical := formatCanonicalChipName(prefix, subsys, devBase); canonical != "" {
			cands = append(cands, canonical)
			return cands
		}
		parent := filepath.Dir(cur)
		if parent == cur {
			break
		}
		cur = parent
	}

	cands = append(cands, fmt.Sprintf("%s-virtual-0", prefix))
	return cands
}

// formatCanonicalChipName maps Linux sysfs device subsystem/name into
// libsensors chip naming (see lm-sensors lib/sysfs.c classify_device).
func formatCanonicalChipName(prefix, subsys, devBase string) string {
	switch subsys {
	case "platform", "of_platform":
		// e.g. "nct6775.656" -> 656 == 0x0290 -> "nct6798-isa-0290"
		if idx := strings.LastIndexAny(devBase, ".:"); idx >= 0 {
			if addr, err := strconv.Atoi(devBase[idx+1:]); err == nil {
				return fmt.Sprintf("%s-isa-%04x", prefix, addr)
			}
		}
		return fmt.Sprintf("%s-isa-0000", prefix)
	case "pci":
		// e.g. "0000:00:18.3" -> addr = (domain<<16)+(bus<<8)+(slot<<3)+fn
		var domain, bus, slot, fn int
		if n, err := fmt.Sscanf(devBase, "%x:%x:%x.%x", &domain, &bus, &slot, &fn); err == nil && n == 4 {
			addr := (domain << 16) + (bus << 8) + (slot << 3) + fn
			return fmt.Sprintf("%s-pci-%04x", prefix, addr)
		}
		return fmt.Sprintf("%s-pci-0000", prefix)
	case "i2c":
		var bus, addr int
		if n, err := fmt.Sscanf(devBase, "%d-%x", &bus, &addr); err == nil && n == 2 {
			return fmt.Sprintf("%s-i2c-%d-%02x", prefix, bus, addr)
		}
	case "scsi":
		var host, ch, id, lun int
		if n, err := fmt.Sscanf(devBase, "%d:%d:%d:%x", &host, &ch, &id, &lun); err == nil && n == 4 {
			return fmt.Sprintf("%s-scsi-%d-%x", prefix, host, id)
		}
	case "mdio_bus":
		if idx := strings.LastIndex(devBase, ":"); idx >= 0 {
			if addr, err := strconv.Atoi(devBase[idx+1:]); err == nil {
				return fmt.Sprintf("%s-mdio-%x", prefix, addr)
			}
		}
		return fmt.Sprintf("%s-mdio-0", prefix)
	case "acpi":
		return fmt.Sprintf("%s-acpi-0", prefix)
	case "spi":
		var bus, addr int
		if n, err := fmt.Sscanf(devBase, "spi%d.%d", &bus, &addr); err == nil && n == 2 {
			return fmt.Sprintf("%s-spi-%d-%x", prefix, bus, addr)
		}
	}
	return ""
}

func readTrimmedFile(path string) (string, error) {
	b, err := os.ReadFile(path)
	if err != nil {
		return "", err
	}
	return strings.TrimSpace(string(b)), nil
}

func readIntFile(path string) (int, error) {
	s, err := readTrimmedFile(path)
	if err != nil {
		return 0, err
	}
	return strconv.Atoi(s)
}

func readInt64File(path string) (int64, error) {
	s, err := readTrimmedFile(path)
	if err != nil {
		return 0, err
	}
	return strconv.ParseInt(s, 10, 64)
}
