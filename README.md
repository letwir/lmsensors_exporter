lmsensors_exporter [![Build Status](https://travis-ci.org/mdlayher/lmsensors_exporter.svg?branch=master)](https://travis-ci.org/mdlayher/lmsensors_exporter) [![GoDoc](http://godoc.org/github.com/mdlayher/lmsensors_exporter?status.svg)](http://godoc.org/github.com/mdlayher/lmsensors_exporter)
==================

Command `lmsensors_exporter` provides a Prometheus exporter for
[lm_sensors](https://en.wikipedia.org/wiki/Lm_sensors) sensor metrics.
MIT Licensed.

Usage
-----

Available flags for `lmsensors_exporter` include:

```
$ ./lmsensors_exporter -h
Usage of ./lmsensors_exporter:
  -sensors.config string
        path to main libsensors configuration file (default "/etc/sensors3.conf")
  -sensors.config-dir string
        path to libsensors drop-in configuration directory (default "/etc/sensors.d")
  -sysfs.hwmon string
        path to sysfs hwmon directory (default "/sys/class/hwmon")
  -telemetry.addr string
        address for lmsensors exporter (default ":9165")
  -telemetry.path string
        URL path for surfacing collected metrics (default "/metrics")
```

### Label & PWM Support

- Reads `chip` / `label` directives from `/etc/sensors3.conf` (fallback `/etc/sensors.conf`) and `/etc/sensors.d/*` without CGO or subprocesses, surfacing resolved labels in the Prometheus `details` label across voltage, temperature, current, fan, power, frequency, and PWM metrics.
- Exposes Linux hwmon PWM channels (`lmsensors_pwm_percent`, `lmsensors_pwm_raw`, `lmsensors_pwm_enable`, `lmsensors_pwm_mode`) with exact `raw * 100 / 255` percentage scaling, plus hwmon power (`lmsensors_power_*_watts`) and frequency (`lmsensors_frequency_hertz`) collectors.

### Grafana Dashboard

A ready-to-import Grafana dashboard (Prometheus & VictoriaMetrics compatible) covering all collectors—including PWM mode/duty, compute power, device frequencies, and SFP+ optical DDM (dBm)—is available in [`dashboard/lmsensors-exporter.json`](dashboard/lmsensors-exporter.json) (see [`dashboard/README.md`](dashboard/README.md)).
  
  
  
-----

lm_sensors exporterをArm64にも対応させたフォークです。
お手持ちのSingle Board ComputerやMacOSなどでもネイティブに動くGo製アプリです。
  
自宅監視基盤を amd64 / arm64 混在環境で統一運用するため、
既存Exporterのままでは不足していた arm64 対応を補完する目的でフォークしました。
  
armhfはビルドを通していないため未確認です。

ADD: install Service HOWTO
# systemd service install
## lm-sensors install
```
sudo apt-get update
sudo apt-get install lm-sensors
yes | sudo sensors-detect
```
## exporter download
```
ARCH=arm64
# or amd64
sudo wget https://github.com/letwir/lmsensors_exporter/releases/download/0.1.1/lmsensors_exporter-$ARCH -O /usr/local/bin/lmsensors_exporter
sudo chmod +x /usr/local/bin/lmsensors_exporter
```
## enable service
```
sudo tee /etc/systemd/system/lmsensors_exporter.service << EOF
[Unit]
Description=lmsensors exporter service
After=network-online.target

[Service]
Type=simple
ExecStart=/usr/local/bin/lmsensors_exporter
User=root
Group=root
SyslogIdentifier=lmsensors_exporter
Restart=on-failure
RemainAfterExit=no
RestartSec=100ms
StandardOutput=journal
StandardError=journal

[Install]
WantedBy=multi-user.target
EOF

sudo systemctl enable lmsensors_exporter.service
sudo systemctl start lmsensors_exporter.service
```
