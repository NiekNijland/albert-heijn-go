package albertheijn

import (
	"bytes"
	"encoding/json"
	"fmt"
	"strconv"
)

// Number is a JSON number literal exactly as it was written upstream. It is used for every decoded
// number that is not an int64, so that a float such as 100.0 is not rewritten as 100.
type Number string

// Float64 parses the literal.
func (n Number) Float64() (float64, error) {
	parsed, err := strconv.ParseFloat(string(n), 64)
	if err != nil {
		return 0, fmt.Errorf("parsing number literal: %w", err)
	}

	return parsed, nil
}

// String returns the literal.
func (n Number) String() string {
	return string(n)
}

// Object is a JSON object that remembers the order of its keys. All raw Albert Heijn payloads
// (basket, receipts, Bonus sections, recipes, trade items, filters, taxonomy nodes) are returned as
// Objects so that the upstream field names, units and key order survive a round trip.
//
// Values are one of nil, bool, string, int64, Number, float64, []any or *Object. A JSON number
// without a fraction or exponent that fits in an int64 is an int64. Every other number decoded from
// JSON is a Number that keeps its literal, so 100.0, 1.10 and 12345678901234567890 are written back
// exactly as AH sent them. A float64 only occurs in values that the library or a caller builds.
// The zero value and a nil *Object are empty objects.
type Object struct {
	keys   []string
	values map[string]any
}

// NewObject creates an empty Object.
func NewObject() *Object {
	return &Object{values: map[string]any{}}
}

// Set stores a value. Setting an existing key replaces the value and keeps its position.
func (o *Object) Set(key string, value any) {
	if o.values == nil {
		o.values = map[string]any{}
	}

	if _, exists := o.values[key]; !exists {
		o.keys = append(o.keys, key)
	}

	o.values[key] = value
}

// Get returns the value of a key and whether the key exists.
func (o *Object) Get(key string) (any, bool) {
	if o == nil {
		return nil, false
	}

	value, ok := o.values[key]

	return value, ok
}

// Keys returns the keys in upstream order.
func (o *Object) Keys() []string {
	if o == nil {
		return nil
	}

	return append([]string(nil), o.keys...)
}

// Len returns the number of keys.
func (o *Object) Len() int {
	if o == nil {
		return 0
	}

	return len(o.keys)
}

// GetString returns the value of a key when it is a string.
func (o *Object) GetString(key string) (string, bool) {
	value, _ := o.Get(key)
	text, ok := value.(string)

	return text, ok
}

// GetInt returns the value of a key when it is an integer.
func (o *Object) GetInt(key string) (int64, bool) {
	value, _ := o.Get(key)
	number, ok := value.(int64)

	return number, ok
}

// GetFloat returns the value of a key when it is a number.
func (o *Object) GetFloat(key string) (float64, bool) {
	value, _ := o.Get(key)

	switch number := value.(type) {
	case int64:
		return float64(number), true
	case float64:
		return number, true
	case Number:
		parsed, err := number.Float64()

		return parsed, err == nil
	default:
		return 0, false
	}
}

// GetBool returns the value of a key when it is a boolean.
func (o *Object) GetBool(key string) (bool, bool) { //nolint:gocritic // a (value, ok) pair, naming it conflicts with nonamedreturns
	value, _ := o.Get(key)
	flag, ok := value.(bool)

	return flag, ok
}

// GetObject returns the value of a key when it is an object.
func (o *Object) GetObject(key string) (*Object, bool) {
	value, _ := o.Get(key)
	child, ok := value.(*Object)

	return child, ok
}

// GetArray returns the value of a key when it is an array.
func (o *Object) GetArray(key string) ([]any, bool) {
	value, _ := o.Get(key)
	list, ok := value.([]any)

	return list, ok
}

// MarshalJSON encodes the object with its keys in order. Quotes, slashes and non-ASCII text are not
// escaped beyond what the JSON grammar requires, and floats that are whole numbers keep a ".0".
func (o *Object) MarshalJSON() ([]byte, error) {
	if o == nil {
		return []byte("null"), nil
	}

	return appendJSON(nil, o)
}

// UnmarshalJSON decodes a JSON object and keeps the order of its keys.
func (o *Object) UnmarshalJSON(data []byte) error {
	value, err := decodeJSON(string(data), maxJSONDepth)
	if err != nil {
		return fmt.Errorf("decoding object: %w", err)
	}

	decoded, ok := value.(*Object)
	if !ok {
		return fmt.Errorf("decoding object: %w", errNotObject)
	}

	*o = *decoded

	return nil
}

// ParseJSON decodes a JSON document into the value types of Object: nil, bool, string, int64,
// float64, []any and *Object.
func ParseJSON(data []byte) (any, error) {
	value, err := decodeJSON(string(data), maxJSONDepth)
	if err != nil {
		return nil, fmt.Errorf("parsing JSON: %w", err)
	}

	return value, nil
}

// CanonicalJSON encodes a value as indented JSON (two spaces) without HTML escaping and with a
// trailing newline. Use ordered values (structs, Object) to get a stable key order.
func CanonicalJSON(value any) ([]byte, error) {
	var buffer bytes.Buffer

	encoder := json.NewEncoder(&buffer)
	encoder.SetEscapeHTML(false)
	encoder.SetIndent("", "  ")

	if err := encoder.Encode(value); err != nil {
		return nil, fmt.Errorf("encoding canonical JSON: %w", err)
	}

	return buffer.Bytes(), nil
}

func marshalPlain(value any) ([]byte, error) {
	var buffer bytes.Buffer

	encoder := json.NewEncoder(&buffer)
	encoder.SetEscapeHTML(false)

	if err := encoder.Encode(value); err != nil {
		return nil, fmt.Errorf("encoding JSON: %w", err)
	}

	return bytes.TrimSuffix(buffer.Bytes(), []byte("\n")), nil
}
