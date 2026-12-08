package albertheijn_test

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"

	albertheijn "github.com/NiekNijland/albert-heijn-go"
)

func FuzzParsePage(f *testing.F) {
	for _, name := range []string{"category.html"} {
		content, err := os.ReadFile(filepath.Join("testdata", name)) //nolint:gosec // test fixture path
		if err != nil {
			f.Fatal(err)
		}

		f.Add(string(content))
	}

	for _, seed := range []string{
		"",
		"<title>x</title>",
		`<title>AH</title><script type="application/ld+json">{"@type":"Recipe","name":"x"}</script>`,
		`<title>AH</title><script>self.__next_f.push([1,"{\"id\":1,\"slugifiedName\":\"a\"}"])</script>`,
		`<title>AH</title><a href="/producten/product/wi1/x">x</a><a href="/producten/a/b">`,
		"<title>Toegang geblokkeerd</title>",
		"<<<<script><!--",
		strings.Repeat("<a ", 100),
	} {
		f.Add(seed)
	}

	f.Fuzz(func(t *testing.T, page string) {
		result, err := albertheijn.ParsePage(page)
		if err != nil {
			if _, ok := albertheijn.ReasonOf(err); !ok {
				t.Fatalf("error without a reason: %v", err)
			}

			return
		}

		if _, err := albertheijn.CanonicalJSON(result); err != nil {
			t.Fatalf("result cannot be encoded: %v", err)
		}
	})
}

func FuzzParseJSON(f *testing.F) {
	for _, seed := range []string{
		``, `null`, `{}`, `[]`, `{"a":[1,2.0,1e5,-0,12345678901234567890],"b":{"c":"é😀"}}`,
		`{"a":1,"a":2}`, `"\ud800"`, `[[[[[[[[`, "\xff", `{"a" 1}`, `1.`, `01`, `-`, `"\x"`,
		strings.Repeat("[", 1000),
	} {
		f.Add([]byte(seed))
	}

	f.Fuzz(func(t *testing.T, data []byte) {
		value, err := albertheijn.ParseJSON(data)
		if err != nil {
			return
		}

		first, err := albertheijn.CanonicalJSON(value)
		if err != nil {
			t.Fatalf("a parsed value cannot be encoded: %v", err)
		}

		again, err := albertheijn.ParseJSON(first)
		if err != nil {
			t.Fatalf("canonical output does not parse: %v", err)
		}

		second, err := albertheijn.CanonicalJSON(again)
		if err != nil || !bytes.Equal(first, second) {
			t.Fatalf("canonical output is not stable: %v", err)
		}
	})
}
