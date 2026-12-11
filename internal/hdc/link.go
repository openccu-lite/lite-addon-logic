package hdc

import "strings"

// LinkRequest is a link to describe: its two ends as the device list has them, and the
// receiver's LINK paramset (description and values) with the sender as the peer.
type LinkRequest struct {
	Interface   string
	Sender      LinkEnd
	Receiver    LinkEnd
	Description map[string]Param
	Values      map[string]any
	// Lang is de or en (the summary's words).
	Lang    string
	Queries Queries
}

// ProfileRef is a profile in the user's words.
type ProfileRef struct {
	ID          int    `json:"id"`
	Key         string `json:"key"`
	Label       string `json:"label"`
	Description string `json:"description"`
}

// LinkView is what the daemon tells about a link: the profile it follows and the summary.
type LinkView struct {
	Types LinkTypes `json:"types"`
	// Detected is the profile the link follows; nil for a custom setting.
	Detected *ProfileRef `json:"detected,omitempty"`
	// Custom: the values fit no profile, or the link says "expert".
	Custom bool `json:"custom"`
	// Summary is "Treppenhauslicht, 3 min".
	Summary      string       `json:"summary"`
	SummaryParts SummaryParts `json:"summaryParts"`
}

// SummaryParts are the summary's profile and values apart.
type SummaryParts struct {
	Profile string   `json:"profile"`
	Values  []string `json:"values"`
}

// Link describes a link as homematic-device-config's SimpleViewEngine.link does: the profile
// types, the detected profile and the summary.
func (d *Data) Link(r LinkRequest) LinkView {
	types := ProfileTypes(r.Interface, r.Receiver, r.Sender, r.Queries)
	profiles := d.ProfilesFor(types.ReceiverType, types.SenderType)
	receiverType := ResolveAlias(types.ReceiverType, d.aliasTable())
	l := d.labels(r.Lang, r.Receiver.Type)
	found := DetectProfile(r.Values, profiles)
	var detected *Profile
	if found != nil && found.ID != ExpertProfileID {
		detected = found
	}
	ref := func(p *Profile) *ProfileRef {
		label := p.Name.Pick(r.Lang)
		if label == "" {
			label = p.Key
		}
		return &ProfileRef{ID: p.ID, Key: p.Key, Label: label, Description: p.Description.Pick(r.Lang)}
	}
	view := LinkView{Types: types, Custom: detected == nil, SummaryParts: SummaryParts{Values: []string{}}}
	if detected != nil {
		view.Detected = ref(detected)
		view.SummaryParts.Profile = view.Detected.Label
		view.SummaryParts.Values = l.summaryValues(receiverType, l.fields(detected, r.Description), r.Values, r.Description)
	} else {
		expert := ""
		for i := range profiles {
			if profiles[i].ID == ExpertProfileID {
				expert = profiles[i].Name.Pick(r.Lang)
			}
		}
		if expert == "" {
			expert = l.byKey("lblUiModeExpert")
		}
		view.SummaryParts.Profile = expert
		if custom := l.over.Texts.CustomSetting.Pick(r.Lang); custom != "" {
			view.SummaryParts.Profile = custom + " (" + expert + ")"
		}
	}
	view.Summary = strings.Join(append([]string{view.SummaryParts.Profile}, view.SummaryParts.Values...), ", ")
	return view
}

// Defaults are a description's DEFAULT values: a link just made, a channel as it leaves the factory.
func Defaults(desc map[string]Param) map[string]any {
	out := map[string]any{}
	for name, p := range desc {
		if p.Default != nil {
			out[name] = p.Default
		}
	}
	return out
}
