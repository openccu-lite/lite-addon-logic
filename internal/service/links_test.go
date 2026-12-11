package service

import (
	"testing"

	"github.com/openccu-lite/lite-addon-logic/internal/model"
)

func TestChannelWriters(t *testing.T) {
	s, _ := open(t, t.TempDir())
	when := &model.Condition{Op: model.All, Groups: []model.Group{{Op: model.All, Lines: []model.Line{{Variable: "x", Op: model.OpEq, Value: true, Trigger: model.TriggerChange}}}}}
	if _, err := s.CreateVariable(&model.Variable{Name: "X", Type: model.VarBool, Visible: true}, false, admin); err != nil {
		t.Fatal(err)
	}
	for _, p := range []*model.Program{
		{Name: "Zwei", Active: true, Rules: []model.Rule{{When: when, Then: []model.Action{
			{Kind: model.ActionSet, Device: &model.Ref{Interface: "HmIP-RF", Address: "A:1", Param: "STATE"}, To: true},
			{Kind: model.ActionSet, Device: &model.Ref{Interface: "HmIP-RF", Address: "A:1", Param: "ON_TIME"}, To: 5.0},
		}}}},
		{Name: "Eins", Active: true, Rules: []model.Rule{{When: when, Then: []model.Action{
			{Kind: model.ActionChannel, Channel: "HmIP-RF/A:1", Values: []model.ParamValue{{Param: "LEVEL", Value: 1.0}}},
			{Kind: model.ActionVariable, Variable: "x", To: false},
		}}}},
	} {
		if _, err := s.CreateProgram(p, admin); err != nil {
			t.Fatal(err)
		}
	}
	w := s.ChannelWriters()
	got := w["HmIP-RF/A:1"]
	if len(w) != 1 || len(got) != 2 || got[0].Name != "Eins" || got[1].Name != "Zwei" {
		t.Fatalf("%+v", w)
	}
}
