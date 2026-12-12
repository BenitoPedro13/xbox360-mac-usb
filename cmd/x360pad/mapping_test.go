package main

import "testing"

func report(b2, b3, lt, rt byte, lx, ly, rx, ry int16) []byte {
	r := make([]byte, 20)
	r[0], r[1], r[2], r[3], r[4], r[5] = 0x00, 0x14, b2, b3, lt, rt
	for i, v := range []int16{lx, ly, rx, ry} {
		r[6+2*i] = byte(uint16(v))
		r[7+2*i] = byte(uint16(v) >> 8)
	}
	return r
}

func TestDecodeButtonsAndAxes(t *testing.T) {
	cfg := defaultConfig()
	p, raw, ok := decode(report(0x01|0x10, 0x10|0x02, 200, 10, 0, 20000, -20000, 0), cfg)
	if !ok {
		t.Fatal("valid report rejected")
	}
	for _, want := range []string{"dpad_up", "start", "a", "rb", "lt", "lstick_up", "rstick_left"} {
		if !p[want] {
			t.Errorf("%s should be pressed", want)
		}
	}
	for _, not := range []string{"b", "rt", "lstick_down", "rstick_right", "guide"} {
		if p[not] {
			t.Errorf("%s should not be pressed", not)
		}
	}
	if raw.LY != 20000 || raw.RX != -20000 {
		t.Errorf("axes decoded wrong: %+v", raw)
	}
}

func TestDecodeIgnoresNonInputMessages(t *testing.T) {
	if _, _, ok := decode([]byte{0x01, 0x03, 0x06}, defaultConfig()); ok {
		t.Error("LED status message must be ignored")
	}
}

func TestShippedConfigResolves(t *testing.T) {
	cfg, err := loadConfig("../../configs/bluestacks.json")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := cfg.resolve(); err != nil {
		t.Fatal(err)
	}
	if _, err := defaultConfig().resolve(); err != nil {
		t.Fatal(err)
	}
}
