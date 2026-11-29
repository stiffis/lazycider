package command

import (
	"slices"
	"strings"

	"github.com/stiffis/lazycider/internal/text"
)

const maxCandidates = 64

func (set *Set) names() []string {
	out := make([]string, 0, len(set.specs))
	for _, s := range set.specs {
		if s.help != 0 {
			out = append(out, s.name)
		}
	}
	slices.Sort(out)
	return out
}

func (set *Set) optionNames() []string {
	out := make([]string, 0, len(set.opts))
	for _, o := range set.opts {
		if o.kind != optSecret {
			out = append(out, o.name)
		}
	}
	slices.Sort(out)
	return out
}

func prefixed(list []string, p, head string) []string {
	var out []string
	for _, item := range list {
		if strings.HasPrefix(item, p) && item != p {
			out = append(out, head+item)
			if len(out) == maxCandidates {
				break
			}
		}
	}
	return out
}

func (set *Set) values(name string) []string {
	o, ok := set.findOption(name)
	if !ok || o.kind == optSecret {
		return nil
	}
	if o.kind == optBool {
		return []string{"false", "true"}
	}
	return slices.Sorted(slices.Values(o.values))
}

func (set *Set) Complete(line string) []string {
	line = strings.TrimLeft(text.Truncate(text.Sanitize(line), MaxLine), ": ")
	name, rest, spaced := strings.Cut(line, " ")
	if !spaced {
		return prefixed(set.names(), name, "")
	}
	s, ok := set.lookup(strings.TrimSuffix(name, "!"))
	if !ok {
		return nil
	}
	head := name + " "
	arg := strings.TrimLeft(rest, " ")
	switch s.name {
	case "set":
		cut := strings.LastIndexByte(arg, ' ') + 1
		head += arg[:cut]
		word := arg[cut:]
		if opt, v, eq := strings.Cut(word, "="); eq {
			return prefixed(set.values(opt), v, head+opt+"=")
		}
		return prefixed(set.optionNames(), word, head)
	case "colorscheme":
		return prefixed(set.values("colorscheme"), arg, head)
	case "language":
		return prefixed([]string{"en", "es"}, arg, head)
	case "help":
		return prefixed([]string{TopicCommands, TopicKeys, TopicOptions}, arg, head)
	case "edit":
		return prefixed(PageNames(), arg, head)
	case "queue":
		return prefixed([]string{"clear"}, arg, head)
	}
	return nil
}
