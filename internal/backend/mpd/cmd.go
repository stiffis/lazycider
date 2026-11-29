package mpd

import (
	"errors"
	"strconv"
	"strings"
)

var errArgument = errors.New("mpd: invalid command argument")

type command struct {
	name string
	args []string
}

func Quote(arg string) (string, error) {
	if strings.ContainsAny(arg, "\r\n\x00") {
		return "", errArgument
	}
	var b strings.Builder
	b.Grow(len(arg) + 2)
	b.WriteByte('"')
	for i := range len(arg) {
		if arg[i] == '\\' || arg[i] == '"' {
			b.WriteByte('\\')
		}
		b.WriteByte(arg[i])
	}
	b.WriteByte('"')
	return b.String(), nil
}

func cmd(name string, args ...string) command { return command{name: name, args: args} }

func number(n int) string { return strconv.Itoa(n) }

func (c command) appendTo(b *strings.Builder) error {
	b.WriteString(c.name)
	for _, arg := range c.args {
		q, err := Quote(arg)
		if err != nil {
			return err
		}
		b.WriteByte(' ')
		b.WriteString(q)
	}
	b.WriteByte('\n')
	return nil
}

func encode(commands []command) (string, error) {
	var out strings.Builder
	if len(commands) > 1 {
		out.WriteString("command_list_ok_begin\n")
	}
	for _, c := range commands {
		if err := c.appendTo(&out); err != nil {
			return "", err
		}
	}
	if len(commands) > 1 {
		out.WriteString("command_list_end\n")
	}
	return out.String(), nil
}
