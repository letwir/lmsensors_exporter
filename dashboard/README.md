# Grafana Dashboard for `lmsensors_exporter`

Import [`lmsensors-exporter.json`](./lmsensors-exporter.json) into Grafana (**Dashboards → Import → Upload dashboard JSON file**).

## Compatibility

- **Grafana**: 10.x / 11.x+ (`schemaVersion: 39`)
- **Datasources**: Prometheus and VictoriaMetrics (Prometheus-compatible datasource)

## Included Sections

1. **Overview**: Monitored host count, highest valid temperature, active fan count, total compute power (deduplicated across instantaneous/average power), active temperature/fan/current alarms, and chassis intrusion alarms.
2. **Temperatures**: Time-series chart (`lmsensors_temperature_degrees_celsius`) and hottest-first bar gauge displaying resolved `sensors.conf` `details` labels.
3. **Fans & PWM Control**: Fan RPM (`lmsensors_fan_rpm`), exact PWM duty cycle (`lmsensors_pwm_percent = raw * 100 / 255`), and a combined PWM controller status table (`lmsensors_pwm_percent`, `lmsensors_pwm_raw`, `lmsensors_pwm_enable`, `lmsensors_pwm_mode`).
4. **Power & Frequency**: Compute/system instantaneous, average, and cap power (`lmsensors_power_*_watts`) and device clock frequencies (`lmsensors_frequency_hertz`).
5. **SFP+ Optical Transceivers (DDM)**: Automatic dBm conversion (`10 * log10(W * 1000)`) for `TX_power`/`RX_power`, SFP+ module temperature, and laser bias current.
6. **Voltages & Currents**: Raw sysfs ADC voltages (`lmsensors_voltage_volts`) and currents (`lmsensors_current_amperes`).
7. **Alarms & Chassis Intrusion**: Consolidated status table for temperature/fan/current/intrusion alarms, plus a dedicated voltage alarm table (`lmsensors_voltage_alarm`).

## Template Variables

- `datasource`: Prometheus / VictoriaMetrics datasource selector
- `instance`: Target host selector (multi-select / All)
- `device`: hwmon chip selector (e.g. `nct6798-isa-0290`, `k10temp-pci-00c3`, `sfp_p2`)
- `details`: Resolved `sensors.conf` / sysfs label filter (`All` uses `.*` so unlabeled sensors remain visible)
