package internal

import (
	"testing"

	"github.com/godbus/dbus/v5"
)

func TestParseHintsFontSize(t *testing.T) {
	old := FixedFontSize
	defer func() { FixedFontSize = old }()

	for _, tt := range []struct {
		size  any
		fixed bool
		want  uint8
	}{
		{int32(-1), false, 13},
		{int32(0), false, 13},
		{int32(256), false, 13},
		{"30", false, 13},
		{int32(1), false, 1},
		{int32(255), false, 255},
		{int32(30), true, 13},
	} {
		FixedFontSize = tt.fixed
		nf := NewNotification()
		nf.font_size.value = 13
		parse_hints(&nf, map[string]dbus.Variant{"x-hyprnotify-font-size": dbus.MakeVariant(tt.size)})
		if nf.font_size.value != tt.want {
			t.Errorf("size %#v (fixed %t): got %d, want %d", tt.size, tt.fixed, nf.font_size.value, tt.want)
		}
	}
}

func TestParseHintsIcon(t *testing.T) {
	for _, value := range []any{int32(-1), int32(6), "3"} {
		nf := NewNotification()
		nf.icon.padding = "  "
		want := nf
		parse_hints(&nf, map[string]dbus.Variant{"x-hyprnotify-icon": dbus.MakeVariant(value)})
		if nf != want {
			t.Errorf("invalid icon %#v changed notification", value)
		}
	}

	for id := int32(0); id <= 5; id++ {
		nf := NewNotification()
		parse_hints(&nf, map[string]dbus.Variant{
			"urgency":           dbus.MakeVariant(uint8(2)),
			"x-hyprnotify-icon": dbus.MakeVariant(id),
		})
		if nf.icon.value != id || nf.color.value != nf.color.DEFAULT || nf.time_ms != 60000 {
			t.Errorf("icon %d: got icon %d, color %q, timeout %d", id, nf.icon.value, nf.color.value, nf.time_ms)
		}
	}
}

func TestParseHintsColor(t *testing.T) {
	for _, tt := range []struct {
		color any
		want  string
	}{
		{"#", "0"},
		{"abcde", "0"},
		{"abcdef0", "0"},
		{"#abcdex", "0"},
		{int32(1), "0"},
		{"#aB0123", "rgb(aB0123)"},
		{"aB0123", "rgb(aB0123)"},
		{"", "0"},
	} {
		nf := NewNotification()
		parse_hints(&nf, map[string]dbus.Variant{
			"x-hyprnotify-icon":  dbus.MakeVariant(int32(3)),
			"x-hyprnotify-color": dbus.MakeVariant(tt.color),
		})
		if nf.color.value != tt.want {
			t.Errorf("color %#v: got %q, want %q", tt.color, nf.color.value, tt.want)
		}
	}
}

func TestParseHintsInvalidOverrides(t *testing.T) {
	nf := NewNotification()
	want := nf
	want.set_urgency(2)
	parse_hints(&nf, map[string]dbus.Variant{
		"urgency":            dbus.MakeVariant(uint8(2)),
		"x-hyprnotify-icon":  dbus.MakeVariant(int32(-1)),
		"x-hyprnotify-color": dbus.MakeVariant("#abc"),
	})
	if nf != want {
		t.Error("invalid hints overrode critical urgency")
	}
}
