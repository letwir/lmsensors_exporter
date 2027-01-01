package lmsensorsexporter

import (
	"fmt"
	"log"
	"math"
	"strconv"
	"strings"

	"github.com/prometheus/client_golang/prometheus"
)

const (
	maxComputeBytes = 4096
	maxComputeOps   = 256
	maxComputeDepth = 32
)

type computeOp struct {
	kind  byte
	value float64
}

// computeExpression is an immutable, bounded postfix program. An invalid
// directive remains present so it cannot silently fall back to an unscaled value.
type computeExpression struct {
	ops []computeOp
	err error
}

type computeParser struct {
	text string
	pos  int
	ops  []computeOp
}

func compileCompute(text string) computeExpression {
	if len(text) > maxComputeBytes {
		return computeExpression{err: fmt.Errorf("expression exceeds %d bytes", maxComputeBytes)}
	}
	p := computeParser{text: text}
	err := p.sum(0)
	p.space()
	if err == nil && p.pos != len(p.text) {
		err = fmt.Errorf("unexpected token at byte %d", p.pos)
	}
	return computeExpression{ops: p.ops, err: err}
}

func (p *computeParser) space() {
	for p.pos < len(p.text) && strings.ContainsRune(" \t\r\n", rune(p.text[p.pos])) {
		p.pos++
	}
}

func (p *computeParser) emit(kind byte, value float64) error {
	if len(p.ops) >= maxComputeOps {
		return fmt.Errorf("expression exceeds %d operations", maxComputeOps)
	}
	p.ops = append(p.ops, computeOp{kind: kind, value: value})
	return nil
}

func (p *computeParser) sum(depth int) error {
	if err := p.product(depth); err != nil {
		return err
	}
	for {
		p.space()
		if p.pos == len(p.text) || (p.text[p.pos] != '+' && p.text[p.pos] != '-') {
			return nil
		}
		op := p.text[p.pos]
		p.pos++
		if err := p.product(depth); err != nil {
			return err
		}
		if err := p.emit(op, 0); err != nil {
			return err
		}
	}
}

func (p *computeParser) product(depth int) error {
	if err := p.unary(depth); err != nil {
		return err
	}
	for {
		p.space()
		if p.pos == len(p.text) || (p.text[p.pos] != '*' && p.text[p.pos] != '/') {
			return nil
		}
		op := p.text[p.pos]
		p.pos++
		if err := p.unary(depth); err != nil {
			return err
		}
		if err := p.emit(op, 0); err != nil {
			return err
		}
	}
}

func (p *computeParser) unary(depth int) error {
	if depth > maxComputeDepth {
		return fmt.Errorf("expression exceeds nesting depth %d", maxComputeDepth)
	}
	p.space()
	if p.pos == len(p.text) {
		return fmt.Errorf("missing operand")
	}
	op := p.text[p.pos]
	if op == '-' || op == '^' || op == '`' {
		p.pos++
		if err := p.unary(depth + 1); err != nil {
			return err
		}
		if op == '-' {
			op = 'n'
		}
		return p.emit(op, 0)
	}
	if op == '(' {
		p.pos++
		if err := p.sum(depth + 1); err != nil {
			return err
		}
		p.space()
		if p.pos == len(p.text) || p.text[p.pos] != ')' {
			return fmt.Errorf("missing closing parenthesis")
		}
		p.pos++
		return nil
	}
	if op == '@' {
		p.pos++
		return p.emit('@', 0)
	}
	start := p.pos
	for p.pos < len(p.text) && (p.text[p.pos] >= '0' && p.text[p.pos] <= '9' || p.text[p.pos] == '.') {
		p.pos++
	}
	if p.pos < len(p.text) && (p.text[p.pos] == 'e' || p.text[p.pos] == 'E') {
		p.pos++
		if p.pos < len(p.text) && (p.text[p.pos] == '+' || p.text[p.pos] == '-') {
			p.pos++
		}
		for p.pos < len(p.text) && p.text[p.pos] >= '0' && p.text[p.pos] <= '9' {
			p.pos++
		}
	}
	value, err := strconv.ParseFloat(p.text[start:p.pos], 64)
	if err != nil || !finite(value) {
		return fmt.Errorf("invalid constant at byte %d", start)
	}
	return p.emit('c', value)
}

func finite(value float64) bool { return !math.IsNaN(value) && !math.IsInf(value, 0) }

func (e computeExpression) evaluate(input float64) (float64, error) {
	if e.err != nil {
		return 0, e.err
	}
	if !finite(input) {
		return 0, fmt.Errorf("nonfinite input")
	}
	var stack [maxComputeOps]float64
	n := 0
	for _, op := range e.ops {
		switch op.kind {
		case '@':
			stack[n] = input
			n++
		case 'c':
			stack[n] = op.value
			n++
		case 'n':
			stack[n-1] = -stack[n-1]
		case '^':
			stack[n-1] = math.Exp(stack[n-1])
		case '`':
			stack[n-1] = math.Log(stack[n-1])
		default:
			right, left := stack[n-1], stack[n-2]
			n--
			switch op.kind {
			case '+':
				stack[n-1] = left + right
			case '-':
				stack[n-1] = left - right
			case '*':
				stack[n-1] = left * right
			case '/':
				stack[n-1] = left / right
			}
		}
		if !finite(stack[n-1]) {
			return 0, fmt.Errorf("nonfinite result")
		}
	}
	if n != 1 {
		return 0, fmt.Errorf("missing expression")
	}
	return stack[0], nil
}

type featureConfig struct {
	ignored bool
	compute *computeExpression
}

type sensorConfig map[string]map[string]featureConfig

func (c sensorConfig) ignored(device, feature string) bool { return c[device][feature].ignored }

// measurement is called only at emission, after conversion from sysfs units.
// Keeping the result as float64 also avoids truncating computed fan RPM.
func (c sensorConfig) measurement(ch chan<- prometheus.Metric, desc *prometheus.Desc, device, feature string, value float64, labels ...string) {
	if expr := c[device][feature].compute; expr != nil {
		var err error
		value, err = expr.evaluate(value)
		if err != nil {
			log.Printf("[WARN] compute %s/%s: %v; omitting measurement", device, feature, err)
			return
		}
	}
	ch <- prometheus.MustNewConstMetric(desc, prometheus.GaugeValue, value, labels...)
}
