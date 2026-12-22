package state

import (
	"encoding/json"
	"os"
	"path/filepath"
	"testing"
)

func TestPerKeyActiveRoundTrip(t *testing.T) {
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	store, err := NewStore()
	if err != nil {
		t.Fatal(err)
	}

	st := Default()
	st.PerKey = PerKey{
		Brightness: 3,
		Colors:     map[string]RGB{"esc": {255, 0, 0}, "a": {1, 2, 3}},
		Active:     true,
	}
	if err := store.Save(st); err != nil {
		t.Fatal(err)
	}

	got, err := store.Load()
	if err != nil {
		t.Fatal(err)
	}
	if !got.PerKey.Active {
		t.Fatalf("PerKey.Active = false, want true")
	}
	if got.PerKey.Brightness != 3 {
		t.Fatalf("PerKey.Brightness = %d, want 3", got.PerKey.Brightness)
	}
	if got.PerKey.Colors["esc"] != (RGB{255, 0, 0}) || got.PerKey.Colors["a"] != (RGB{1, 2, 3}) {
		t.Fatalf("PerKey.Colors = %v, want saved colors", got.PerKey.Colors)
	}

	data, err := os.ReadFile(filepath.Join(store.Dir(), "state.json"))
	if err != nil {
		t.Fatal(err)
	}
	var raw map[string]any
	if err := json.Unmarshal(data, &raw); err != nil {
		t.Fatal(err)
	}
	pk, ok := raw["per_key"].(map[string]any)
	if !ok {
		t.Fatalf("per_key missing in state.json")
	}
	if active, _ := pk["active"].(bool); !active {
		t.Fatalf("state.json per_key.active = %v, want true", pk["active"])
	}
}

func TestLegacyStateWithoutActiveLoadsAsInactive(t *testing.T) {
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	store, err := NewStore()
	if err != nil {
		t.Fatal(err)
	}

	legacy := `{
		"lighting": {"mode": 1, "r": 10, "g": 20, "b": 30, "brightness": 5, "speed": 3},
		"per_key": {"brightness": 5, "colors": {"esc": [255, 0, 0]}}
	}`
	if err := os.WriteFile(filepath.Join(store.Dir(), "state.json"), []byte(legacy), 0o600); err != nil {
		t.Fatal(err)
	}

	got, err := store.Load()
	if err != nil {
		t.Fatal(err)
	}
	if got.PerKey.Active {
		t.Fatalf("legacy PerKey.Active = true, want false")
	}
	if got.PerKey.Colors["esc"] != (RGB{255, 0, 0}) {
		t.Fatalf("legacy colors not loaded: %v", got.PerKey.Colors)
	}
}

func TestInactivePerKeyOmitsActiveField(t *testing.T) {
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	store, err := NewStore()
	if err != nil {
		t.Fatal(err)
	}
	st := Default()
	st.PerKey.Colors = map[string]RGB{"a": {1, 2, 3}}
	st.PerKey.Active = false
	if err := store.Save(st); err != nil {
		t.Fatal(err)
	}
	data, err := os.ReadFile(filepath.Join(store.Dir(), "state.json"))
	if err != nil {
		t.Fatal(err)
	}
	var raw struct {
		PerKey map[string]json.RawMessage `json:"per_key"`
	}
	if err := json.Unmarshal(data, &raw); err != nil {
		t.Fatal(err)
	}
	if _, present := raw.PerKey["active"]; present {
		t.Fatalf("active field should be omitted when false")
	}
}
