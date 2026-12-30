package core

import "testing"

func TestCheckSettingNewTypes(t *testing.T) {
	for _, ok := range [][2]string{{"font", "Plus Jakarta Sans"}, {"toggle", "true"}, {"phone", "628123456789"}, {"location", "-6.17,106.82"}} {
		if err := checkSetting("k", ok[0], ok[1]); err != nil {
			t.Errorf("%v: %v", ok, err)
		}
	}
	for _, bad := range [][2]string{{"font", "x';color:red"}, {"toggle", "yes"}, {"phone", "0812-3"}, {"location", "99,10"}, {"location", "a,b"}} {
		if err := checkSetting("k", bad[0], bad[1]); err == nil {
			t.Errorf("accepted %v", bad)
		}
	}
}
