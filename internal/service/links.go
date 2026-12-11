package service

import (
	"sort"

	"github.com/openccu-lite/lite-addon-logic/internal/model"
)

// ChannelWriter is a program that writes a channel (a "set" or "channel" activity).
type ChannelWriter struct {
	Key  string
	Name string
}

// ChannelWriters answers, by "Interface/ADDRESS:CH", the programs whose activities write the
// channel: what the link list marks and the output view names as a feeder. Sorted by name.
func (s *Service) ChannelWriters() map[string][]ChannelWriter {
	s.mu.Lock()
	defer s.mu.Unlock()
	seen := map[string]map[string]bool{}
	out := map[string][]ChannelWriter{}
	add := func(channel, key, name string) {
		if seen[channel] == nil {
			seen[channel] = map[string]bool{}
		}
		if seen[channel][key] {
			return
		}
		seen[channel][key] = true
		out[channel] = append(out[channel], ChannelWriter{Key: key, Name: name})
	}
	for key, p := range s.set.Programs {
		for _, rule := range p.Rules {
			for _, a := range rule.Then {
				switch {
				case a.Kind == model.ActionSet && a.Device != nil:
					add(a.Device.Channel(), key, p.Name)
				case a.Kind == model.ActionChannel && a.Channel != "":
					add(a.Channel, key, p.Name)
				}
			}
		}
	}
	for _, list := range out {
		sort.Slice(list, func(a, b int) bool {
			if list[a].Name != list[b].Name {
				return list[a].Name < list[b].Name
			}
			return list[a].Key < list[b].Key
		})
	}
	return out
}
