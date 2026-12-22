package events

import (
	"errors"
	"testing"
	"time"

	"github.com/ldgnu/openaula/internal/state"
)

type fakeApplier struct {
	lighting  []state.Lighting
	perkey    []state.PerKey
	perKeyErr error
}

func (f *fakeApplier) ApplyLighting(l state.Lighting) error {
	f.lighting = append(f.lighting, l)
	return nil
}

func (f *fakeApplier) ApplyPerKey(pk state.PerKey) error {
	f.perkey = append(f.perkey, pk)
	return f.perKeyErr
}

func newTestStore(t *testing.T, st state.Settings) *state.Store {
	t.Helper()
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	store, err := state.NewStore()
	if err != nil {
		t.Fatal(err)
	}
	if err := store.Save(st); err != nil {
		t.Fatal(err)
	}
	return store
}

func perKeySettings(active bool) state.Settings {
	st := state.Default()
	st.Lighting = state.Lighting{Mode: 11, R: 1, G: 2, B: 3, Brightness: 4, Speed: 2}
	st.PerKey = state.PerKey{
		Brightness: 5,
		Colors:     map[string]state.RGB{"esc": {255, 0, 0}, "a": {0, 255, 0}},
		Active:     active,
	}
	return st
}

func TestShouldRestorePerKey(t *testing.T) {
	cases := []struct {
		name string
		pk   state.PerKey
		want bool
	}{
		{"active with colors", state.PerKey{Active: true, Colors: map[string]state.RGB{"a": {1, 2, 3}}}, true},
		{"active without colors", state.PerKey{Active: true, Colors: map[string]state.RGB{}}, false},
		{"inactive with colors", state.PerKey{Active: false, Colors: map[string]state.RGB{"a": {1, 2, 3}}}, false},
		{"inactive empty", state.PerKey{}, false},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := shouldRestorePerKey(tc.pk); got != tc.want {
				t.Fatalf("shouldRestorePerKey = %v, want %v", got, tc.want)
			}
		})
	}
}

func TestRestoreConfigPerKey(t *testing.T) {
	st := perKeySettings(true)
	fake := &fakeApplier{}
	if err := restoreConfig(fake, capture(st)); err != nil {
		t.Fatal(err)
	}
	if len(fake.lighting) != 0 {
		t.Fatalf("ApplyLighting called %d times, want 0", len(fake.lighting))
	}
	if len(fake.perkey) != 1 {
		t.Fatalf("ApplyPerKey called %d times, want 1", len(fake.perkey))
	}
	got := fake.perkey[0]
	if !got.Active || got.Brightness != 5 || got.Colors["esc"] != (state.RGB{255, 0, 0}) {
		t.Fatalf("restored per-key mismatch: %+v", got)
	}
}

func TestRestoreConfigLighting(t *testing.T) {
	st := perKeySettings(false)
	fake := &fakeApplier{}
	if err := restoreConfig(fake, capture(st)); err != nil {
		t.Fatal(err)
	}
	if len(fake.perkey) != 0 {
		t.Fatalf("ApplyPerKey called %d times, want 0", len(fake.perkey))
	}
	if len(fake.lighting) != 1 || fake.lighting[0] != st.Lighting {
		t.Fatalf("restored lighting = %+v, want %+v", fake.lighting, st.Lighting)
	}
}

func TestRestoreConfigKeepsLightingOff(t *testing.T) {
	st := state.Default()
	st.Lighting = state.Lighting{Mode: 0}
	fake := &fakeApplier{}
	if err := restoreConfig(fake, capture(st)); err != nil {
		t.Fatal(err)
	}
	if len(fake.lighting) != 1 || fake.lighting[0].Mode != 0 {
		t.Fatalf("restored lighting = %+v, want Mode 0", fake.lighting)
	}
}

func TestRestoreConfigPerKeyErrorIsReturned(t *testing.T) {
	st := perKeySettings(true)
	fake := &fakeApplier{perKeyErr: errors.New("device asleep")}
	if err := restoreConfig(fake, capture(st)); err == nil {
		t.Fatalf("restoreConfig err = nil, want error")
	}
}

func TestFlashRestoresPerKeyMode(t *testing.T) {
	store := newTestStore(t, perKeySettings(true))
	fake := &fakeApplier{}
	f := &flasher{svc: fake, store: store, duration: time.Millisecond}
	f.flash([3]uint8{255, 0, 0})

	if len(fake.lighting) != 1 {
		t.Fatalf("ApplyLighting called %d times, want 1 burst", len(fake.lighting))
	}
	burst := fake.lighting[0]
	if burst.Mode != 1 || burst.R != 255 || burst.G != 0 || burst.B != 0 {
		t.Fatalf("burst = %+v, want red static", burst)
	}
	if len(fake.perkey) != 1 {
		t.Fatalf("ApplyPerKey called %d times, want 1 restore", len(fake.perkey))
	}
	if !fake.perkey[0].Active || fake.perkey[0].Colors["a"] != (state.RGB{0, 255, 0}) {
		t.Fatalf("restored per-key mismatch: %+v", fake.perkey[0])
	}

	got, err := store.Load()
	if err != nil {
		t.Fatal(err)
	}
	if !got.PerKey.Active {
		t.Fatalf("state.json per_key.active changed after flash")
	}
	if got.Lighting != (state.Lighting{Mode: 11, R: 1, G: 2, B: 3, Brightness: 4, Speed: 2}) {
		t.Fatalf("state.json lighting changed after flash: %+v", got.Lighting)
	}
}

func TestFlashRestoresUniformLightingWhenPerKeyInactive(t *testing.T) {
	st := perKeySettings(false)
	st.Lighting = state.Lighting{Mode: 0}
	store := newTestStore(t, st)
	fake := &fakeApplier{}
	f := &flasher{svc: fake, store: store, duration: time.Millisecond}
	f.flash([3]uint8{0, 0, 255})

	if len(fake.perkey) != 0 {
		t.Fatalf("ApplyPerKey called %d times, want 0", len(fake.perkey))
	}
	if len(fake.lighting) != 2 {
		t.Fatalf("ApplyLighting called %d times, want burst+restore", len(fake.lighting))
	}
	if fake.lighting[0].Mode != 1 || fake.lighting[0].B != 255 {
		t.Fatalf("burst = %+v, want blue static", fake.lighting[0])
	}
	if fake.lighting[1] != st.Lighting {
		t.Fatalf("restore = %+v, want %+v", fake.lighting[1], st.Lighting)
	}
}

func TestFlashDoesNotBreakOnPerKeyRestoreError(t *testing.T) {
	store := newTestStore(t, perKeySettings(true))
	fake := &fakeApplier{perKeyErr: errors.New("temporary hidraw error")}
	f := &flasher{svc: fake, store: store, duration: time.Millisecond}
	f.flash([3]uint8{255, 255, 255})
	if len(fake.perkey) != 1 {
		t.Fatalf("ApplyPerKey attempted %d times, want 1", len(fake.perkey))
	}
}

func TestOverlayRestoresSnapshot(t *testing.T) {
	st := perKeySettings(true)
	fake := &fakeApplier{}
	o := &overlay{svc: fake}
	o.stash(st)
	o.restore()

	if len(fake.perkey) != 1 {
		t.Fatalf("ApplyPerKey called %d times, want 1", len(fake.perkey))
	}
	if !fake.perkey[0].Active || len(fake.perkey[0].Colors) != 2 {
		t.Fatalf("overlay restored wrong per-key: %+v", fake.perkey[0])
	}
	// Second restore is a no-op.
	o.restore()
	if len(fake.perkey) != 1 || len(fake.lighting) != 0 {
		t.Fatalf("second restore made extra calls")
	}
}

func TestOverlayRestoresLightingWhenPerKeyInactive(t *testing.T) {
	st := perKeySettings(false)
	fake := &fakeApplier{}
	o := &overlay{svc: fake}
	o.stash(st)
	o.restore()

	if len(fake.perkey) != 0 {
		t.Fatalf("ApplyPerKey called %d times, want 0", len(fake.perkey))
	}
	if len(fake.lighting) != 1 || fake.lighting[0] != st.Lighting {
		t.Fatalf("overlay restored lighting = %+v, want %+v", fake.lighting, st.Lighting)
	}
}
