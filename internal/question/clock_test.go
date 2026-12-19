package question

import (
	"slices"
	"testing"
)

// A preference is the pins Astrolog is asked for, each a set and never a
// toggle, and the default is the zero value.
func TestAClockPreferenceIsItsPins(t *testing.T) {
	for _, tc := range []struct {
		pref ClockPref
		want []string
	}{
		{ClockPref{}, []string{"=Yt", "_Yd"}},
		{ClockPref{Hours12: true}, []string{"_Yt", "_Yd"}},
		{ClockPref{DayFirst: true}, []string{"=Yt", "=Yd"}},
		{ClockPref{Hours12: true, DayFirst: true}, []string{"_Yt", "=Yd"}},
	} {
		if got := tc.pref.Clock().Pins(); !slices.Equal(got, tc.want) {
			t.Errorf("%+v pins %v, want %v", tc.pref, got, tc.want)
		}
	}
}
