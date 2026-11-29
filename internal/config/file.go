package config

import (
	"bytes"
	"encoding/json"
	"errors"
	"slices"
	"strconv"
	"strings"

	"github.com/stiffis/lazycider/internal/i18n"
	"github.com/stiffis/lazycider/internal/text"
)

type Layer map[Path]string

func (l Layer) Clone() Layer {
	out := make(Layer, len(l))
	for k, v := range l {
		out[k] = v
	}
	return out
}

type Decoded struct {
	Layer    Layer
	Unknown  []string
	Warnings []Warning
	Newer    bool
}

type RejectError struct{ Reason string }

func (e *RejectError) Error() string { return "config.json rejected: " + e.Reason }

func reject(reason string) error { return &RejectError{Reason: reason} }

func pathNames() map[string]Path {
	m := make(map[string]Path, PathCount)
	for p := PathThemeMode; p < PathCount; p++ {
		m[p.String()] = p
	}
	return m
}

func hasChildren(names map[string]Path, prefix string) bool {
	for n := range names {
		if strings.HasPrefix(n, prefix+".") {
			return true
		}
	}
	return false
}

func Decode(b []byte) (Decoded, error) {
	if len(b) > MaxBytes {
		return Decoded{}, reject("larger than 64 KiB")
	}
	var top map[string]json.RawMessage
	dec := json.NewDecoder(bytes.NewReader(b))
	dec.UseNumber()
	if err := dec.Decode(&top); err != nil {
		var ute *json.UnmarshalTypeError
		if errors.As(err, &ute) {
			return Decoded{}, reject("top level is not an object")
		}
		return Decoded{}, reject("syntax error")
	}
	if top == nil {
		return Decoded{}, reject("top level is not an object")
	}
	if dec.More() {
		return Decoded{}, reject("trailing data")
	}
	d := Decoded{Layer: Layer{}}
	if raw, ok := top["version"]; ok {
		v, err := strconv.Atoi(strings.TrimSpace(string(raw)))
		if err != nil || v < 1 {
			return Decoded{}, reject("bad version")
		}
		d.Newer = v > Version
	}
	delete(top, "version")
	d.walk(pathNames(), "", top)
	return d, nil
}

func (d *Decoded) unknownKey(full string) {
	if d.Newer || len(d.Unknown) >= maxUnknown {
		return
	}
	d.Unknown = append(d.Unknown, text.Clean(full, maxKeyName))
}

func (d *Decoded) invalid(p Path, detail string) {
	d.Warnings = append(d.Warnings, Warning{Path: p.String(), Key: i18n.SettingsWarnInvalid, Detail: text.Clean(detail, maxKeyName)})
}

func (d *Decoded) walk(names map[string]Path, prefix string, obj map[string]json.RawMessage) {
	keys := make([]string, 0, len(obj))
	for k := range obj {
		keys = append(keys, k)
	}
	slices.Sort(keys)
	for _, k := range keys {
		full := k
		if prefix != "" {
			full = prefix + "." + k
		}
		raw := obj[k]
		if p, ok := names[full]; ok {
			if v, ok := d.leaf(p, raw); ok {
				d.Layer[p] = v
			}
			continue
		}
		if !hasChildren(names, full) {
			d.unknownKey(full)
			continue
		}
		var child map[string]json.RawMessage
		if err := json.Unmarshal(raw, &child); err != nil || child == nil {
			d.unknownKey(full)
			continue
		}
		d.walk(names, full, child)
	}
}

func (d *Decoded) leaf(p Path, raw json.RawMessage) (string, bool) {
	spec := SpecOf(p)
	switch spec.Kind {
	case KindEnum, KindString:
		var s string
		if json.Unmarshal(raw, &s) != nil {
			d.invalid(p, "not a string")
			return "", false
		}
		return text.Clean(s, maxPath), true
	case KindBool:
		var b bool
		if json.Unmarshal(raw, &b) != nil {
			d.invalid(p, "not true or false")
			return "", false
		}
		return strconv.FormatBool(b), true
	case KindInt:
		var n int
		if json.Unmarshal(raw, &n) != nil {
			d.invalid(p, "not a whole number")
			return "", false
		}
		return strconv.Itoa(n), true
	case KindWidth:
		var n int
		if json.Unmarshal(raw, &n) == nil {
			return strconv.Itoa(n), true
		}
		var s string
		if json.Unmarshal(raw, &s) == nil && s == "auto" {
			return s, true
		}
		d.invalid(p, `not "auto" or a number`)
		return "", false
	case KindList:
		return d.list(p, spec, raw)
	case KindMap:
		var m map[string]string
		if json.Unmarshal(raw, &m) != nil {
			d.invalid(p, "not an object of strings")
			return "", false
		}
		keys := make([]string, 0, len(m))
		for k := range m {
			keys = append(keys, k)
		}
		slices.Sort(keys)
		parts := make([]string, 0, len(keys))
		for _, k := range keys {
			parts = append(parts, text.Clean(k, maxKeyName)+"="+text.Clean(m[k], maxKeyName))
		}
		return strings.Join(parts, ","), true
	}
	return "", false
}

func (d *Decoded) list(p Path, spec Spec, raw json.RawMessage) (string, bool) {
	var items []map[string]json.RawMessage
	if json.Unmarshal(raw, &items) != nil {
		d.invalid(p, "not a list")
		return "", false
	}
	if len(items) > maxListItems {
		d.invalid(p, "more than 8 entries")
		return "", false
	}
	parts := make([]string, 0, len(items))
	for _, it := range items {
		var id string
		var on = true
		if json.Unmarshal(it["id"], &id) != nil {
			d.invalid(p, "entry without an id")
			continue
		}
		if raw, ok := it[spec.ItemKey]; ok && json.Unmarshal(raw, &on) != nil {
			d.invalid(p, spec.ItemKey+" is not true or false")
			continue
		}
		known, ok := spec.id(id)
		if !ok {
			d.unknownKey(p.String() + "." + id)
			continue
		}
		if !on {
			known = "!" + known
		}
		parts = append(parts, known)
	}
	return strings.Join(parts, ","), true
}

func Encode(l Layer) ([]byte, error) {
	root := map[string]any{"version": Version}
	for p, v := range l {
		if p == PathVersion || p >= PathCount {
			continue
		}
		segs := strings.Split(p.String(), ".")
		node := root
		for _, s := range segs[:len(segs)-1] {
			next, ok := node[s].(map[string]any)
			if !ok {
				next = map[string]any{}
				node[s] = next
			}
			node = next
		}
		node[segs[len(segs)-1]] = encodeLeaf(p, v)
	}
	b, err := json.MarshalIndent(root, "", "  ")
	if err != nil {
		return nil, err
	}
	return append(b, '\n'), nil
}

func encodeLeaf(p Path, v string) any {
	spec := SpecOf(p)
	switch spec.Kind {
	case KindBool:
		return v == "true"
	case KindInt:
		n, _ := strconv.Atoi(v)
		return n
	case KindWidth:
		if v == "auto" {
			return v
		}
		n, _ := strconv.Atoi(v)
		return n
	case KindList:
		ts := toggles(v)
		out := make([]map[string]any, len(ts))
		for i, t := range ts {
			out[i] = map[string]any{"id": t.ID, spec.ItemKey: t.On}
		}
		return out
	case KindMap:
		m := map[string]string{}
		for _, o := range overrides(v) {
			m[o.Role] = o.Color
		}
		return m
	}
	return v
}
