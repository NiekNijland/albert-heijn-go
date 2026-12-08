package albertheijn

import (
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"strconv"
	"strings"
	"unicode/utf8"
)

var errUnsupportedFloat = errors.New("unsupported float value")

const (
	hexAlphabet    = "0123456789abcdef"
	plainFloatLow  = 1e-5
	plainFloatHigh = 1e15
)

// appendJSON writes the compact JSON form of the generic value types used by Object.
func appendJSON(buffer []byte, value any) ([]byte, error) {
	switch typed := value.(type) {
	case nil:
		return append(buffer, "null"...), nil
	case bool:
		return strconv.AppendBool(buffer, typed), nil
	case string:
		return appendJSONString(buffer, typed), nil
	case int:
		return strconv.AppendInt(buffer, int64(typed), 10), nil
	case int64:
		return strconv.AppendInt(buffer, typed, 10), nil
	case Number:
		return append(buffer, typed...), nil
	case float64:
		return appendJSONFloat(buffer, typed)
	case *Object:
		return appendJSONObject(buffer, typed)
	case []any:
		return appendJSONArray(buffer, typed)
	default:
		encoded, err := marshalPlain(typed)
		if err != nil {
			return nil, err
		}

		return append(buffer, encoded...), nil
	}
}

func appendJSONObject(buffer []byte, object *Object) ([]byte, error) {
	if object == nil {
		return append(buffer, "null"...), nil
	}

	buffer = append(buffer, '{')

	for index, key := range object.keys {
		if index > 0 {
			buffer = append(buffer, ',')
		}

		buffer = appendJSONString(buffer, key)
		buffer = append(buffer, ':')

		var err error

		buffer, err = appendJSON(buffer, object.values[key])
		if err != nil {
			return nil, err
		}
	}

	return append(buffer, '}'), nil
}

func appendJSONArray(buffer []byte, list []any) ([]byte, error) {
	buffer = append(buffer, '[')

	for index, item := range list {
		if index > 0 {
			buffer = append(buffer, ',')
		}

		var err error

		buffer, err = appendJSON(buffer, item)
		if err != nil {
			return nil, err
		}
	}

	return append(buffer, ']'), nil
}

func appendJSONFloat(buffer []byte, number float64) ([]byte, error) {
	if math.IsNaN(number) || math.IsInf(number, 0) {
		return nil, fmt.Errorf("%w: %v", errUnsupportedFloat, number)
	}

	magnitude := math.Abs(number)
	if number != 0 && (magnitude < plainFloatLow || magnitude >= plainFloatHigh) {
		return strconv.AppendFloat(buffer, number, 'e', -1, 64), nil
	}

	text := strconv.FormatFloat(number, 'f', -1, 64)
	if !strings.Contains(text, ".") {
		text += ".0"
	}

	return append(buffer, text...), nil
}

func appendJSONString(buffer []byte, text string) []byte {
	buffer = append(buffer, '"')

	for index := 0; index < len(text); {
		char := text[index]

		if char < utf8.RuneSelf {
			buffer = appendASCII(buffer, char)
			index++

			continue
		}

		decoded, size := utf8.DecodeRuneInString(text[index:])

		switch {
		case decoded == utf8.RuneError && size == 1:
			buffer = append(buffer, `�`...)
		default:
			buffer = append(buffer, text[index:index+size]...)
		}

		index += size
	}

	return append(buffer, '"')
}

func appendASCII(buffer []byte, char byte) []byte {
	switch char {
	case '"', '\\':
		return append(buffer, '\\', char)
	case '\b':
		return append(buffer, `\b`...)
	case '\f':
		return append(buffer, `\f`...)
	case '\n':
		return append(buffer, `\n`...)
	case '\r':
		return append(buffer, `\r`...)
	case '\t':
		return append(buffer, `\t`...)
	}

	if char < ' ' {
		return append(buffer, '\\', 'u', '0', '0', hexAlphabet[char>>4], hexAlphabet[char&0xF])
	}

	return append(buffer, char)
}

var _ json.Marshaler = (*Object)(nil)
