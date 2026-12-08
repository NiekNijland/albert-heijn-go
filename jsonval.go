package albertheijn

import "math"

// valueOf returns the value of a key, nil when the key is absent.
func valueOf(object *Object, key string) any {
	value, _ := object.Get(key)

	return value
}

// asObject accepts an object, or an empty array like PHP does for an empty JSON collection.
func asObject(value any, outcomeUnknown bool) (*Object, error) {
	switch typed := value.(type) {
	case *Object:
		return typed, nil
	case []any:
		if len(typed) == 0 {
			return NewObject(), nil
		}
	}

	return nil, malformed(outcomeUnknown)
}

func asObjects(value any) ([]*Object, error) {
	list, ok := value.([]any)
	if !ok {
		return nil, malformed(false)
	}

	objects := make([]*Object, 0, len(list))

	for _, item := range list {
		object, err := asObject(item, false)
		if err != nil {
			return nil, err
		}

		objects = append(objects, object)
	}

	return objects, nil
}

// objectsOrEmpty is asObjects for optional keys: absent or null means an empty list.
func objectsOrEmpty(value any) ([]*Object, error) {
	if value == nil {
		return []*Object{}, nil
	}

	return asObjects(value)
}

func requiredString(value any) (string, error) {
	text, ok := value.(string)
	if !ok {
		return "", malformed(false)
	}

	return text, nil
}

// stringOr returns the default for an absent or null value, otherwise the value must be a string.
func stringOr(value any, fallback string) (string, error) {
	if value == nil {
		return fallback, nil
	}

	return requiredString(value)
}

// optionalString returns nil for an absent or null value, otherwise the value must be a string.
func optionalString(value any) (*string, error) {
	if value == nil {
		return nil, nil //nolint:nilnil // an absent optional value is a valid result
	}

	text, err := requiredString(value)
	if err != nil {
		return nil, err
	}

	return &text, nil
}

func requiredInt(value any, minimum int64) (int, error) {
	number, ok := value.(int64)
	if !ok || number < minimum || number > math.MaxInt32*math.MaxInt32 {
		return 0, malformed(false)
	}

	return int(number), nil
}

// optionalBool reads a boolean that defaults to false when absent or null.
func optionalBool(value any) (bool, error) {
	if value == nil {
		return false, nil
	}

	flag, ok := value.(bool)
	if !ok {
		return false, malformed(false)
	}

	return flag, nil
}

// cents converts euros to whole cents; absent or null gives nil.
func cents(value any) (*int, error) {
	var euros float64

	switch typed := value.(type) {
	case nil:
		return nil, nil //nolint:nilnil // an absent price is a valid result
	case int64:
		euros = float64(typed)
	case float64:
		euros = typed
	case Number:
		parsed, err := typed.Float64()
		if err != nil {
			return nil, malformed(false)
		}

		euros = parsed
	default:
		return nil, malformed(false)
	}

	if math.IsInf(euros, 0) || math.IsNaN(euros) || euros < 0 {
		return nil, malformed(false)
	}

	result := int(math.Round(euros * 100)) //nolint:mnd // euros to cents

	return &result, nil
}
