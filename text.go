package albertheijn

import (
	"html"
	"strings"
)

// stripTags removes HTML tags the way a plain text extraction would: markup between < and > is
// dropped, a < followed by whitespace stays text, comments and processing instructions vanish.
func stripTags(text string) string {
	var out strings.Builder

	for index := 0; index < len(text); {
		if text[index] != '<' || index+1 >= len(text) || isHTMLSpace(text[index+1]) {
			out.WriteByte(text[index])
			index++

			continue
		}

		index = skipMarkup(text, index)
	}

	return out.String()
}

func skipMarkup(text string, start int) int {
	rest := text[start:]

	if strings.HasPrefix(rest, "<!--") {
		if end := strings.Index(rest[len("<!--"):], "-->"); end >= 0 {
			return start + len("<!--") + end + len("-->")
		}

		return len(text)
	}

	var quote byte

	for index := start + 1; index < len(text); index++ {
		char := text[index]

		switch {
		case quote != 0:
			if char == quote {
				quote = 0
			}
		case char == '"' || char == '\'':
			quote = char
		case char == '>':
			return index + 1
		}
	}

	return len(text)
}

func isHTMLSpace(char byte) bool {
	switch char {
	case ' ', '\t', '\n', '\r', '\f', '\v':
		return true
	default:
		return false
	}
}

// cleanDescription turns an HTML snippet into trimmed plain text.
func cleanDescription(snippet string) string {
	return phpTrim(html.UnescapeString(stripTags(snippet)))
}

// unescapeEntities decodes character references that end in a semicolon. A bare ampersand, as in
// the query string of a URL, stays as it is.
func unescapeEntities(text string) string {
	if !strings.Contains(text, "&") {
		return text
	}

	const maxEntityLength = 32

	var out strings.Builder

	for index := 0; index < len(text); {
		if text[index] != '&' {
			out.WriteByte(text[index])
			index++

			continue
		}

		end := strings.IndexByte(text[index:], ';')
		if end < 0 || end > maxEntityLength || !entityBody(text[index+1:index+end]) {
			out.WriteByte('&')
			index++

			continue
		}

		out.WriteString(html.UnescapeString(text[index : index+end+1]))
		index += end + 1
	}

	return out.String()
}

func entityBody(body string) bool {
	if body == "" {
		return false
	}

	for index := range len(body) {
		char := body[index]
		if !isAlphanumeric(char) && char != '#' {
			return false
		}
	}

	return true
}

func isAlphanumeric(char byte) bool {
	return char >= 'a' && char <= 'z' || char >= 'A' && char <= 'Z' || char >= '0' && char <= '9'
}
