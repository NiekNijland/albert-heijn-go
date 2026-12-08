package albertheijn_test

import (
	"encoding/json"
	"strings"
	"testing"

	albertheijn "github.com/NiekNijland/albert-heijn-go"
)

func TestObjectKeepsKeyOrderAndFirstPositionOfDuplicates(t *testing.T) {
	t.Parallel()

	object := mustParse(t, `{"b":1,"a":2,"b":3}`)

	equal(t, compact(t, object), `{"b":3,"a":2}`)
	equal(t, strings.Join(object.Keys(), ","), "b,a")
	equal(t, object.Len(), 2)
}

func TestObjectNumberTypes(t *testing.T) {
	t.Parallel()

	object := mustParse(t, `{"i":5,"f":5.0,"e":1e2,"big":12345678901234567890,"neg":-3,"zero":0.0}`)

	if _, ok := object.GetInt("i"); !ok {
		t.Error("5 should be an integer")
	}

	if _, ok := object.GetInt("f"); ok {
		t.Error("5.0 should be a float")
	}

	if _, ok := object.GetInt("big"); ok {
		t.Error("an int64 overflow should not be an integer")
	}

	if value, ok := object.GetFloat("i"); !ok || value != 5 {
		t.Error("GetFloat should accept integers")
	}

	equal(t, compact(t, object), `{"i":5,"f":5.0,"e":1e2,"big":12345678901234567890,"neg":-3,"zero":0.0}`)
}

func TestObjectEncodingDoesNotEscapeHTMLAndEscapesControls(t *testing.T) {
	t.Parallel()

	object := albertheijn.NewObject()
	object.Set("html", "<a href=\"x\">&</a> / é \u2028\u2029 \x01 \t")

	encoded := compact(t, object)

	equal(t, encoded, "{\"html\":\"<a href=\\\"x\\\">&</a> / é \u2028\u2029 \\u0001 \\t\"}")

	if !json.Valid([]byte(encoded)) {
		t.Fatal("encoded object is not valid JSON")
	}
}

func TestCanonicalJSONIndentsWithTwoSpacesAndEndsWithNewline(t *testing.T) {
	t.Parallel()

	encoded, err := albertheijn.CanonicalJSON(mustParse(t, `{"a":[1,{"b":null}],"c":"<>"}`))
	mustNoError(t, err)

	equal(t, string(encoded), "{\n  \"a\": [\n    1,\n    {\n      \"b\": null\n    }\n  ],\n  \"c\": \"<>\"\n}\n")
}

func TestObjectAccessors(t *testing.T) {
	t.Parallel()

	object := mustParse(t, `{"s":"x","b":true,"o":{"k":1},"a":[1],"n":null}`)

	if value, ok := object.GetString("s"); !ok || value != "x" {
		t.Error("GetString")
	}

	if value, ok := object.GetBool("b"); !ok || !value {
		t.Error("GetBool")
	}

	if child, ok := object.GetObject("o"); !ok || child.Len() != 1 {
		t.Error("GetObject")
	}

	if list, ok := object.GetArray("a"); !ok || len(list) != 1 {
		t.Error("GetArray")
	}

	if _, ok := object.GetString("missing"); ok {
		t.Error("missing key")
	}

	var empty *albertheijn.Object

	if empty.Len() != 0 || empty.Keys() != nil {
		t.Error("nil object is empty")
	}

	if _, ok := empty.Get("a"); ok {
		t.Error("nil object has no keys")
	}

	encoded, err := empty.MarshalJSON()
	mustNoError(t, err)
	equal(t, string(encoded), "null")

	var zero albertheijn.Object

	zero.Set("k", "v")
	equal(t, compact(t, &zero), `{"k":"v"}`)
}

func TestParseJSONRejectsInvalidDocuments(t *testing.T) {
	t.Parallel()

	for name, document := range map[string]string{
		"empty":            ``,
		"trailing comma":   `[1,]`,
		"object comma":     `{"a":1,}`,
		"leading zero":     `01`,
		"bare fraction":    `1.`,
		"bad exponent":     `1e`,
		"single quotes":    `{'a':1}`,
		"unterminated":     `"abc`,
		"control char":     "\"a\nb\"",
		"bad escape":       `"\x"`,
		"lone high":        `"\ud800"`,
		"lone low":         `"\udc00"`,
		"short unicode":    `"\u12"`,
		"bad unicode":      `"\u+123"`,
		"trailing data":    `{} {}`,
		"missing colon":    `{"a" 1}`,
		"missing key":      `{1:2}`,
		"unclosed object":  `{"a":1`,
		"unclosed array":   `[1`,
		"literal":          `nul`,
		"invalid utf8":     "\"\xff\"",
		"invalid utf8 esc": "\"\\n\xff\"",
		"overflow":         `1e999`,
		"deep":             strings.Repeat("[", 600) + strings.Repeat("]", 600),
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			if _, err := albertheijn.ParseJSON([]byte(document)); err == nil {
				t.Fatalf("%q should not parse", document)
			}
		})
	}
}

func TestParseJSONAcceptsValidDocuments(t *testing.T) {
	t.Parallel()

	for _, document := range []string{`null`, `true`, `false`, ` [ ] `, `{}`, `"\u00e9\ud83d\ude00\n\/"`, `-0.5e-3`, `[[[[]]]]`, `{"a":{"b":[1,2,{"c":"d"}]}}`} {
		if _, err := albertheijn.ParseJSON([]byte(document)); err != nil {
			t.Errorf("%q should parse: %v", document, err)
		}
	}
}

func TestObjectUnmarshalRejectsNonObjects(t *testing.T) {
	t.Parallel()

	var object albertheijn.Object

	if err := object.UnmarshalJSON([]byte(`[1]`)); err == nil {
		t.Error("an array is not an object")
	}

	if err := object.UnmarshalJSON([]byte(`{`)); err == nil {
		t.Error("broken JSON is not an object")
	}

	if err := json.Unmarshal([]byte(`{"z":1,"a":2}`), &object); err != nil {
		t.Fatalf("json.Unmarshal: %v", err)
	}

	equal(t, compact(t, &object), `{"z":1,"a":2}`)
}

func TestObjectMarshalsInsideStandardEncoding(t *testing.T) {
	t.Parallel()

	encoded, err := json.Marshal(map[string]any{"o": mustParse(t, `{"b":1,"a":2.5}`)})
	mustNoError(t, err)
	equal(t, string(encoded), `{"o":{"b":1,"a":2.5}}`)
}
