package main

import (
	"fmt"
	"strconv"
	"strings"
)

// Minimal pure-Go recursive Lua literal parser for the generated data tables
// this loader ingests (OneForAll ExtraData/ProfessionTools). Supports nested
// tables with positional, name=, and [key]= entries, quoted strings with
// escapes, numbers, booleans, nil, and -- / --[[ ]] comments. No deps.

type luaTable struct {
	Arr []any          // positional entries in order (Lua 1-based index-1)
	Str map[string]any // name = value entries
	Int map[int64]any  // [int] = value entries
}

func (t *luaTable) getStr(key string) (string, bool) {
	if t == nil || t.Str == nil {
		return "", false
	}
	v, ok := t.Str[key].(string)
	return v, ok
}

func (t *luaTable) getNum(key string) (float64, bool) {
	if t == nil || t.Str == nil {
		return 0, false
	}
	v, ok := t.Str[key].(float64)
	return v, ok
}

func (t *luaTable) getTable(key string) (*luaTable, bool) {
	if t == nil || t.Str == nil {
		return nil, false
	}
	v, ok := t.Str[key].(*luaTable)
	return v, ok
}

type luaParser struct {
	s   string
	pos int
}

func (p *luaParser) skip() {
	for p.pos < len(p.s) {
		c := p.s[p.pos]
		if c == ' ' || c == '\t' || c == '\r' || c == '\n' {
			p.pos++
			continue
		}
		if c == '-' && p.pos+1 < len(p.s) && p.s[p.pos+1] == '-' {
			if p.pos+3 < len(p.s) && p.s[p.pos+2] == '[' && p.s[p.pos+3] == '[' {
				end := strings.Index(p.s[p.pos+4:], "]]")
				if end < 0 {
					p.pos = len(p.s)
					return
				}
				p.pos += 4 + end + 2
				continue
			}
			for p.pos < len(p.s) && p.s[p.pos] != '\n' {
				p.pos++
			}
			continue
		}
		return
	}
}

func (p *luaParser) peek() byte {
	if p.pos >= len(p.s) {
		return 0
	}
	return p.s[p.pos]
}

func isIdentStart(c byte) bool {
	return c == '_' || (c >= 'a' && c <= 'z') || (c >= 'A' && c <= 'Z')
}
func isIdentChar(c byte) bool {
	return isIdentStart(c) || (c >= '0' && c <= '9')
}

func (p *luaParser) parseIdent() string {
	start := p.pos
	for p.pos < len(p.s) && isIdentChar(p.s[p.pos]) {
		p.pos++
	}
	return p.s[start:p.pos]
}

func (p *luaParser) parseString() (string, error) {
	q := p.s[p.pos]
	if q == '[' && p.pos+1 < len(p.s) && p.s[p.pos+1] == '[' {
		end := strings.Index(p.s[p.pos+2:], "]]")
		if end < 0 {
			return "", fmt.Errorf("unterminated [[ string at %d", p.pos)
		}
		v := p.s[p.pos+2 : p.pos+2+end]
		p.pos += 2 + end + 2
		return v, nil
	}
	p.pos++ // opening quote
	var b strings.Builder
	for p.pos < len(p.s) {
		c := p.s[p.pos]
		if c == q {
			p.pos++
			return b.String(), nil
		}
		if c == '\\' && p.pos+1 < len(p.s) {
			n := p.s[p.pos+1]
			switch n {
			case 'n':
				b.WriteByte('\n')
			case 't':
				b.WriteByte('\t')
			case 'r':
				b.WriteByte('\r')
			default:
				b.WriteByte(n)
			}
			p.pos += 2
			continue
		}
		b.WriteByte(c)
		p.pos++
	}
	return "", fmt.Errorf("unterminated string at %d", p.pos)
}

func (p *luaParser) parseNumber() (float64, error) {
	start := p.pos
	if p.peek() == '-' || p.peek() == '+' {
		p.pos++
	}
	for p.pos < len(p.s) {
		c := p.s[p.pos]
		if (c >= '0' && c <= '9') || c == '.' || c == 'e' || c == 'E' || c == '-' || c == '+' {
			p.pos++
			continue
		}
		break
	}
	txt := p.s[start:p.pos]
	v, err := strconv.ParseFloat(txt, 64)
	if err != nil {
		return 0, fmt.Errorf("bad number %q at %d", txt, start)
	}
	return v, nil
}

func (p *luaParser) parseValue() (any, error) {
	p.skip()
	switch c := p.peek(); {
	case c == '{':
		return p.parseTable()
	case c == '"' || c == '\'':
		return p.parseString()
	case c == '[':
		// long string as a bare value
		return p.parseString()
	case c == '-' || (c >= '0' && c <= '9'):
		// negative number vs -- comment: skip() already ate comments, but a
		// '-' here was not followed by '-' (comment would be consumed).
		return p.parseNumber()
	case isIdentStart(c):
		id := p.parseIdent()
		switch id {
		case "true":
			return true, nil
		case "false":
			return false, nil
		case "nil":
			return nil, nil
		default:
			// Bare identifiers (variable refs) do not occur in data literals;
			// surface them as their name so misuse is visible, not silent.
			return id, nil
		}
	default:
		return nil, fmt.Errorf("unexpected char %q at %d", c, p.pos)
	}
}

func (p *luaParser) parseTable() (*luaTable, error) {
	p.pos++ // '{'
	t := &luaTable{Str: map[string]any{}, Int: map[int64]any{}}
	for {
		p.skip()
		if p.pos >= len(p.s) {
			return nil, fmt.Errorf("unterminated table")
		}
		if p.peek() == '}' {
			p.pos++
			return t, nil
		}
		// [key] = value
		if p.peek() == '[' {
			p.pos++
			p.skip()
			kv, err := p.parseValue()
			if err != nil {
				return nil, err
			}
			p.skip()
			if p.peek() != ']' {
				return nil, fmt.Errorf("expected ] at %d", p.pos)
			}
			p.pos++
			p.skip()
			if p.peek() != '=' {
				return nil, fmt.Errorf("expected = after [key] at %d", p.pos)
			}
			p.pos++
			v, err := p.parseValue()
			if err != nil {
				return nil, err
			}
			switch k := kv.(type) {
			case float64:
				t.Int[int64(k)] = v
			case string:
				t.Str[k] = v
			default:
				return nil, fmt.Errorf("unsupported table key type %T at %d", kv, p.pos)
			}
		} else if isIdentStart(p.peek()) {
			save := p.pos
			id := p.parseIdent()
			p.skip()
			if p.peek() == '=' {
				p.pos++
				v, err := p.parseValue()
				if err != nil {
					return nil, err
				}
				t.Str[id] = v
			} else {
				p.pos = save
				v, err := p.parseValue()
				if err != nil {
					return nil, err
				}
				t.Arr = append(t.Arr, v)
			}
		} else {
			v, err := p.parseValue()
			if err != nil {
				return nil, err
			}
			t.Arr = append(t.Arr, v)
		}
		p.skip()
		if p.peek() == ',' || p.peek() == ';' {
			p.pos++
		}
	}
}

// parseLuaAssignment finds "<name> = <literal>" in src and parses the literal
// value that follows the first '=' after name.
func parseLuaAssignment(src, name string) (any, error) {
	idx := strings.Index(src, name)
	if idx < 0 {
		return nil, fmt.Errorf("assignment %q not found", name)
	}
	eq := strings.IndexByte(src[idx+len(name):], '=')
	if eq < 0 {
		return nil, fmt.Errorf("no = after %q", name)
	}
	p := &luaParser{s: src, pos: idx + len(name) + eq + 1}
	return p.parseValue()
}

// luaToPlain converts a parsed literal into JSON-friendly plain Go values
// (tables with only positional entries become arrays; int-keyed tables become
// objects with decimal string keys; named tables become objects).
func luaToPlain(v any) any {
	t, ok := v.(*luaTable)
	if !ok {
		return v
	}
	if len(t.Str) == 0 && len(t.Int) == 0 {
		arr := make([]any, len(t.Arr))
		for i, e := range t.Arr {
			arr[i] = luaToPlain(e)
		}
		return arr
	}
	out := map[string]any{}
	for k, e := range t.Str {
		out[k] = luaToPlain(e)
	}
	for k, e := range t.Int {
		out[strconv.FormatInt(k, 10)] = luaToPlain(e)
	}
	if len(t.Arr) > 0 {
		arr := make([]any, len(t.Arr))
		for i, e := range t.Arr {
			arr[i] = luaToPlain(e)
		}
		out["_array"] = arr
	}
	return out
}
