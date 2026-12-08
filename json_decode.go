package albertheijn

import (
	"errors"
	"fmt"
	"strconv"
	"strings"
	"unicode/utf16"
	"unicode/utf8"
)

const (
	maxJSONDepth     = 512
	hexDigits        = 4
	surrogateLowBase = 0xDC00
)

var (
	errInvalidJSON = errors.New("invalid JSON")
	errNotObject   = errors.New("not a JSON object")
)

type jsonParser struct {
	src      string
	pos      int
	maxDepth int
}

// decodeJSON parses a complete document, rejecting trailing data and nesting beyond maxDepth.
func decodeJSON(src string, maxDepth int) (any, error) {
	parser := &jsonParser{src: src, maxDepth: maxDepth}

	value, err := parser.value(0)
	if err != nil {
		return nil, err
	}

	parser.skipSpace()

	if parser.pos != len(parser.src) {
		return nil, fmt.Errorf("%w: trailing data", errInvalidJSON)
	}

	return value, nil
}

func (p *jsonParser) fail(reason string) error {
	return fmt.Errorf("%w: %s at offset %d", errInvalidJSON, reason, p.pos)
}

func (p *jsonParser) skipSpace() {
	for p.pos < len(p.src) {
		switch p.src[p.pos] {
		case ' ', '\t', '\n', '\r':
			p.pos++
		default:
			return
		}
	}
}

func (p *jsonParser) value(depth int) (any, error) {
	p.skipSpace()

	if p.pos >= len(p.src) {
		return nil, p.fail("unexpected end")
	}

	switch char := p.src[p.pos]; {
	case char == '{':
		return p.object(depth + 1)
	case char == '[':
		return p.array(depth + 1)
	case char == '"':
		return p.str()
	case char == '-' || (char >= '0' && char <= '9'):
		return p.number()
	default:
		return p.literal()
	}
}

func (p *jsonParser) literal() (any, error) {
	for _, candidate := range [...]struct {
		text  string
		value any
	}{{"true", true}, {"false", false}, {"null", nil}} {
		if strings.HasPrefix(p.src[p.pos:], candidate.text) {
			p.pos += len(candidate.text)

			return candidate.value, nil
		}
	}

	return nil, p.fail("unexpected character")
}

func (p *jsonParser) object(depth int) (any, error) {
	if depth > p.maxDepth {
		return nil, p.fail("nesting too deep")
	}

	p.pos++
	object := NewObject()

	p.skipSpace()

	if p.consume('}') {
		return object, nil
	}

	for {
		p.skipSpace()

		if p.pos >= len(p.src) || p.src[p.pos] != '"' {
			return nil, p.fail("expected object key")
		}

		key, err := p.str()
		if err != nil {
			return nil, err
		}

		p.skipSpace()

		if !p.consume(':') {
			return nil, p.fail("expected colon")
		}

		value, err := p.value(depth)
		if err != nil {
			return nil, err
		}

		object.Set(key, value)
		p.skipSpace()

		if p.consume('}') {
			return object, nil
		}

		if !p.consume(',') {
			return nil, p.fail("expected comma or closing brace")
		}
	}
}

func (p *jsonParser) array(depth int) (any, error) {
	if depth > p.maxDepth {
		return nil, p.fail("nesting too deep")
	}

	p.pos++
	list := []any{}

	p.skipSpace()

	if p.consume(']') {
		return list, nil
	}

	for {
		value, err := p.value(depth)
		if err != nil {
			return nil, err
		}

		list = append(list, value)
		p.skipSpace()

		if p.consume(']') {
			return list, nil
		}

		if !p.consume(',') {
			return nil, p.fail("expected comma or closing bracket")
		}
	}
}

func (p *jsonParser) consume(char byte) bool {
	if p.pos < len(p.src) && p.src[p.pos] == char {
		p.pos++

		return true
	}

	return false
}

func (p *jsonParser) digits() int {
	start := p.pos

	for p.pos < len(p.src) && p.src[p.pos] >= '0' && p.src[p.pos] <= '9' {
		p.pos++
	}

	return p.pos - start
}

func (p *jsonParser) number() (any, error) {
	start := p.pos
	floating := false

	p.consume('-')

	switch {
	case p.consume('0'):
	case p.digits() == 0:
		return nil, p.fail("invalid number")
	}

	if p.consume('.') {
		floating = true

		if p.digits() == 0 {
			return nil, p.fail("invalid fraction")
		}
	}

	if p.pos < len(p.src) && (p.src[p.pos] == 'e' || p.src[p.pos] == 'E') {
		floating = true
		p.pos++

		if p.pos < len(p.src) && (p.src[p.pos] == '+' || p.src[p.pos] == '-') {
			p.pos++
		}

		if p.digits() == 0 {
			return nil, p.fail("invalid exponent")
		}
	}

	return p.convertNumber(p.src[start:p.pos], floating)
}

func (p *jsonParser) convertNumber(text string, floating bool) (any, error) {
	if !floating && text != "-0" {
		if integer, err := strconv.ParseInt(text, 10, 64); err == nil {
			return integer, nil
		}
	}

	if _, err := strconv.ParseFloat(text, 64); err != nil {
		return nil, p.fail("number out of range")
	}

	return Number(text), nil
}

func (p *jsonParser) str() (string, error) {
	p.pos++
	start := p.pos

	for p.pos < len(p.src) {
		char := p.src[p.pos]

		switch {
		case char == '"':
			text := p.src[start:p.pos]
			p.pos++

			if !utf8.ValidString(text) {
				return "", p.fail("invalid UTF-8")
			}

			return text, nil
		case char == '\\':
			return p.escapedString(start)
		case char < ' ':
			return "", p.fail("control character in string")
		default:
			p.pos++
		}
	}

	return "", p.fail("unterminated string")
}

func (p *jsonParser) escapedString(start int) (string, error) {
	var builder strings.Builder

	builder.WriteString(p.src[start:p.pos])

	for p.pos < len(p.src) {
		char := p.src[p.pos]

		switch {
		case char == '"':
			p.pos++

			text := builder.String()
			if !utf8.ValidString(text) {
				return "", p.fail("invalid UTF-8")
			}

			return text, nil
		case char == '\\':
			if err := p.escape(&builder); err != nil {
				return "", err
			}
		case char < ' ':
			return "", p.fail("control character in string")
		default:
			builder.WriteByte(char)
			p.pos++
		}
	}

	return "", p.fail("unterminated string")
}

func (p *jsonParser) escape(builder *strings.Builder) error {
	p.pos++

	if p.pos >= len(p.src) {
		return p.fail("unterminated escape")
	}

	char := p.src[p.pos]
	p.pos++

	if char == 'u' {
		return p.unicodeEscape(builder)
	}

	replacement, ok := simpleEscapes[char]
	if !ok {
		return p.fail("invalid escape")
	}

	builder.WriteByte(replacement)

	return nil
}

var simpleEscapes = map[byte]byte{ //nolint:gochecknoglobals // immutable lookup table
	'"': '"', '\\': '\\', '/': '/', 'b': '\b', 'f': '\f', 'n': '\n', 'r': '\r', 't': '\t',
}

func (p *jsonParser) hex4() (rune, error) {
	if p.pos+hexDigits > len(p.src) {
		return 0, p.fail("short unicode escape")
	}

	code, err := strconv.ParseUint(p.src[p.pos:p.pos+hexDigits], 16, 32)
	if err != nil || strings.ContainsAny(p.src[p.pos:p.pos+hexDigits], "+-_") {
		return 0, p.fail("invalid unicode escape")
	}

	p.pos += hexDigits

	return rune(code), nil //nolint:gosec // four hex digits always fit in a rune
}

func (p *jsonParser) unicodeEscape(builder *strings.Builder) error {
	first, err := p.hex4()
	if err != nil {
		return err
	}

	switch {
	case utf16.IsSurrogate(first) && first >= surrogateLowBase:
		return p.fail("unpaired low surrogate")
	case utf16.IsSurrogate(first):
		if !strings.HasPrefix(p.src[p.pos:], `\u`) {
			return p.fail("unpaired high surrogate")
		}

		p.pos += len(`\u`)

		second, err := p.hex4()
		if err != nil {
			return err
		}

		combined := utf16.DecodeRune(first, second)
		if combined == utf8.RuneError {
			return p.fail("unpaired high surrogate")
		}

		builder.WriteRune(combined)
	default:
		builder.WriteRune(first)
	}

	return nil
}
