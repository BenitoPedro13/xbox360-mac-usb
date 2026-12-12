package main

import (
	"encoding/json"
	"fmt"
	"os"
	"sort"
	"strings"
)

// Inputs are named controls produced from one 20-byte XUSB report.
// Sticks and triggers become digital inputs past a threshold so they can
// drive keys (e.g. BlueStacks "D-pad"/WASD controls).
var inputNames = []string{
	"a", "b", "x", "y", "lb", "rb", "lt", "rt",
	"start", "back", "guide", "ls", "rs",
	"dpad_up", "dpad_down", "dpad_left", "dpad_right",
	"lstick_up", "lstick_down", "lstick_left", "lstick_right",
	"rstick_up", "rstick_down", "rstick_left", "rstick_right",
}

type Config struct {
	// StickThreshold is the deflection (0..32767) past which a stick
	// direction counts as pressed. ~40% avoids drift on worn pads.
	StickThreshold int `json:"stick_threshold"`
	// TriggerThreshold is the pull (0..255) past which LT/RT count as pressed.
	TriggerThreshold int `json:"trigger_threshold"`
	// Keys maps an input name to a key name; leave an input out to ignore it.
	Keys map[string]string `json:"keys"`
}

// Defaults chosen for the BlueStacks Air keymapping editor: no modifier keys,
// no keys BlueStacks reserves for its own shortcuts.
func defaultConfig() Config {
	return Config{
		StickThreshold:   13000,
		TriggerThreshold: 60,
		Keys: map[string]string{
			"lstick_up": "w", "lstick_left": "a", "lstick_down": "s", "lstick_right": "d",
			"rstick_up": "up", "rstick_left": "left", "rstick_down": "down", "rstick_right": "right",
			"dpad_up": "1", "dpad_down": "2", "dpad_left": "3", "dpad_right": "4",
			"a": "space", "b": "f", "x": "r", "y": "g",
			"lb": "q", "rb": "e", "lt": "c", "rt": "v",
			"ls": "b", "rs": "n",
			"start": "return", "back": "escape",
		},
	}
}

func loadConfig(path string) (Config, error) {
	cfg := defaultConfig()
	if path == "" {
		return cfg, nil
	}
	raw, err := os.ReadFile(path)
	if err != nil {
		return cfg, err
	}
	var fileCfg Config
	if err := json.Unmarshal(raw, &fileCfg); err != nil {
		return cfg, fmt.Errorf("%s: %w", path, err)
	}
	if fileCfg.StickThreshold > 0 {
		cfg.StickThreshold = fileCfg.StickThreshold
	}
	if fileCfg.TriggerThreshold > 0 {
		cfg.TriggerThreshold = fileCfg.TriggerThreshold
	}
	if fileCfg.Keys != nil {
		cfg.Keys = fileCfg.Keys // a config file replaces the whole key map
	}
	return cfg, nil
}

// resolve validates names and returns input -> keycode.
func (c Config) resolve() (map[string]uint16, error) {
	valid := map[string]bool{}
	for _, n := range inputNames {
		valid[n] = true
	}
	out := map[string]uint16{}
	for input, key := range c.Keys {
		if !valid[input] {
			return nil, fmt.Errorf("unknown input %q (valid: %s)", input, strings.Join(inputNames, " "))
		}
		code, err := lookupKey(key)
		if err != nil {
			return nil, fmt.Errorf("input %q: %w", input, err)
		}
		out[input] = code
	}
	return out, nil
}

// Raw is the decoded analog state, used by -dump.
type Raw struct {
	LT, RT         uint8
	LX, LY, RX, RY int16
}

// decode turns a wired Xbox 360 input report into pressed inputs.
// Layout: [0]=0x00 type, [1]=0x14 length, [2],[3]=buttons, [4]=LT, [5]=RT,
// [6..13]=LX,LY,RX,RY little-endian int16 (Y positive = up).
func decode(r []byte, cfg Config) (map[string]bool, Raw, bool) {
	if len(r) < 14 || r[0] != 0x00 || r[1] < 0x14 {
		return nil, Raw{}, false // LED/status/other message types
	}
	s16 := func(i int) int16 { return int16(uint16(r[i]) | uint16(r[i+1])<<8) }
	raw := Raw{LT: r[4], RT: r[5], LX: s16(6), LY: s16(8), RX: s16(10), RY: s16(12)}
	t, tr := int(cfg.StickThreshold), int(cfg.TriggerThreshold)

	p := map[string]bool{
		"dpad_up": r[2]&0x01 != 0, "dpad_down": r[2]&0x02 != 0,
		"dpad_left": r[2]&0x04 != 0, "dpad_right": r[2]&0x08 != 0,
		"start": r[2]&0x10 != 0, "back": r[2]&0x20 != 0,
		"ls": r[2]&0x40 != 0, "rs": r[2]&0x80 != 0,
		"lb": r[3]&0x01 != 0, "rb": r[3]&0x02 != 0, "guide": r[3]&0x04 != 0,
		"a": r[3]&0x10 != 0, "b": r[3]&0x20 != 0, "x": r[3]&0x40 != 0, "y": r[3]&0x80 != 0,
		"lt": int(raw.LT) > tr, "rt": int(raw.RT) > tr,
		"lstick_up": int(raw.LY) > t, "lstick_down": int(raw.LY) < -t,
		"lstick_right": int(raw.LX) > t, "lstick_left": int(raw.LX) < -t,
		"rstick_up": int(raw.RY) > t, "rstick_down": int(raw.RY) < -t,
		"rstick_right": int(raw.RX) > t, "rstick_left": int(raw.RX) < -t,
	}
	return p, raw, true
}

func pressedList(p map[string]bool) string {
	var on []string
	for k, v := range p {
		if v {
			on = append(on, k)
		}
	}
	sort.Strings(on)
	if len(on) == 0 {
		return "-"
	}
	return strings.Join(on, " ")
}
