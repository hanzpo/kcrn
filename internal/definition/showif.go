package definition

import (
	"fmt"
	"strconv"
	"strings"
	"unicode"
)

func EvalShowIf(expr string, values map[string]int) (bool, error) {
	if strings.TrimSpace(expr) == "" {
		return true, nil
	}
	p := &exprParser{toks: tokenize(expr), vals: values}
	v, err := p.or()
	if err != nil {
		return false, err
	}
	if p.pos != len(p.toks) {
		return false, fmt.Errorf("showIf: unexpected %q", p.toks[p.pos])
	}
	return v != 0, nil
}

func tokenize(s string) []string {
	var out []string
	for i := 0; i < len(s); {
		c := rune(s[i])
		switch {
		case unicode.IsSpace(c):
			i++
		case c == '{':
			j := strings.IndexByte(s[i:], '}')
			if j < 0 {
				out = append(out, s[i:])
				return out
			}
			out = append(out, s[i:i+j+1])
			i += j + 1
		case unicode.IsDigit(c):
			j := i
			for j < len(s) && unicode.IsDigit(rune(s[j])) {
				j++
			}
			out = append(out, s[i:j])
			i = j
		default:
			if i+1 < len(s) {
				two := s[i : i+2]
				switch two {
				case "&&", "||", "==", "!=", ">=", "<=":
					out = append(out, two)
					i += 2
					continue
				}
			}
			out = append(out, string(c))
			i++
		}
	}
	return out
}

type exprParser struct {
	toks []string
	pos  int
	vals map[string]int
}

func (p *exprParser) peek() string {
	if p.pos < len(p.toks) {
		return p.toks[p.pos]
	}
	return ""
}

func (p *exprParser) or() (int, error) {
	l, err := p.and()
	if err != nil {
		return 0, err
	}
	for p.peek() == "||" {
		p.pos++
		r, err := p.and()
		if err != nil {
			return 0, err
		}
		l = b2i(l != 0 || r != 0)
	}
	return l, nil
}

func (p *exprParser) and() (int, error) {
	l, err := p.cmp()
	if err != nil {
		return 0, err
	}
	for p.peek() == "&&" {
		p.pos++
		r, err := p.cmp()
		if err != nil {
			return 0, err
		}
		l = b2i(l != 0 && r != 0)
	}
	return l, nil
}

func (p *exprParser) cmp() (int, error) {
	l, err := p.unary()
	if err != nil {
		return 0, err
	}
	switch op := p.peek(); op {
	case "==", "!=", ">", "<", ">=", "<=":
		p.pos++
		r, err := p.unary()
		if err != nil {
			return 0, err
		}
		switch op {
		case "==":
			return b2i(l == r), nil
		case "!=":
			return b2i(l != r), nil
		case ">":
			return b2i(l > r), nil
		case "<":
			return b2i(l < r), nil
		case ">=":
			return b2i(l >= r), nil
		default:
			return b2i(l <= r), nil
		}
	}
	return l, nil
}

func (p *exprParser) unary() (int, error) {
	t := p.peek()
	p.pos++
	switch {
	case t == "!":
		v, err := p.unary()
		return b2i(v == 0), err
	case t == "(":
		v, err := p.or()
		if err != nil {
			return 0, err
		}
		if p.peek() != ")" {
			return 0, fmt.Errorf("showIf: missing )")
		}
		p.pos++
		return v, nil
	case strings.HasPrefix(t, "{") && strings.HasSuffix(t, "}"):
		name := strings.TrimSpace(t[1 : len(t)-1])
		if i := strings.IndexByte(name, '.'); i >= 0 {
			name = name[:i]
		}
		return p.vals[name], nil
	case t != "" && unicode.IsDigit(rune(t[0])):
		return strconv.Atoi(t)
	}
	return 0, fmt.Errorf("showIf: unexpected %q", t)
}

func b2i(b bool) int {
	if b {
		return 1
	}
	return 0
}
