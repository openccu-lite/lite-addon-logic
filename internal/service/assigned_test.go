package service

import (
	"testing"

	"github.com/openccu-lite/lite-addon-logic/internal/model"
)

// The variables assigned to a channel, by channel, by device, or all of them: a device helper's
// total counts as assigned to its channel.
func TestAssignedVariables(t *testing.T) {
	s, _ := open(t, t.TempDir())
	defer s.Close()
	for _, v := range []*model.Variable{
		{Name: "Fenster offen", Type: model.VarBool, Visible: true, Channel: "HmIP-RF/000A1B2C3D4E03:3"},
		{Name: "anwesend", Type: model.VarBool, Visible: true, Channel: "HmIP-RF/000A1B2C3D4E03:3"},
		{Name: "Zähler", Type: model.VarNumber, Visible: true, Channel: "HmIP-RF/000A1B2C3D4E03:4"},
		{Name: "Anderes Gerät", Type: model.VarString, Visible: true, Channel: "BidCos-RF/000A1B2C3D4E03:1"},
		{Name: "Ohne Kanal", Type: model.VarBool, Visible: true},
		{Name: "Energie", Type: model.VarNumber, Visible: true, Helper: &model.Helper{Kind: model.HelperEnergy, Channel: "HmIP-RF/000A1B2C3D4E12:6", Role: model.RoleTotal}},
	} {
		if _, err := s.CreateVariable(v, nil, admin); err != nil {
			t.Fatalf("%s: %v", v.Name, err)
		}
	}
	for _, c := range []struct {
		iface, address string
		want           []string
	}{
		{"HmIP-RF", "000A1B2C3D4E03", []string{"anwesend", "fenster-offen", "zaehler"}},
		{"HmIP-RF", "000A1B2C3D4E03:3", []string{"anwesend", "fenster-offen"}},
		{"HmIP-RF", "000A1B2C3D4E03:4", []string{"zaehler"}},
		{"HmIP-RF", "000A1B2C3D4E03:0", []string{}},
		{"", "000A1B2C3D4E03:1", []string{"anderes-geraet"}},
		{"BidCos-RF", "000A1B2C3D4E03", []string{"anderes-geraet"}},
		{"HmIP-RF", "000A1B2C3D4E12", []string{"energie"}},
		{"", "", []string{"anderes-geraet", "anwesend", "fenster-offen", "zaehler", "energie"}},
		{"", "NOBODY", []string{}},
	} {
		got := []string{}
		for _, a := range s.AssignedVariables(c.iface, c.address) {
			got = append(got, a.Key)
		}
		if len(got) != len(c.want) {
			t.Errorf("AssignedVariables(%q, %q) = %v, want %v", c.iface, c.address, got, c.want)
			continue
		}
		for i := range got {
			if got[i] != c.want[i] {
				t.Errorf("AssignedVariables(%q, %q) = %v, want %v", c.iface, c.address, got, c.want)
				break
			}
		}
	}
	if a := s.AssignedVariables("", "000A1B2C3D4E12:6"); len(a) != 1 || a[0] != (Assigned{Key: "energie", Name: "Energie", Type: model.VarNumber, Channel: "HmIP-RF/000A1B2C3D4E12:6"}) {
		t.Errorf("the helper's total: %+v", a)
	}
}
