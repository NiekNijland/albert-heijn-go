package albertheijn

import "strings"

// htmlScript is a script element with its raw text.
type htmlScript struct {
	kind string
	text string
}

// htmlAnchor is an anchor element with its href and text content.
type htmlAnchor struct {
	href string
	text string
}

// htmlDocument is what PageParser needs from a page: the first title, every script and every
// anchor, in document order.
type htmlDocument struct {
	title   string
	scripts []htmlScript
	anchors []htmlAnchor
}

// htmlScanner is a small tolerant HTML tokenizer. It never executes anything and never fails.
type htmlScanner struct {
	src       string
	pos       int
	doc       htmlDocument
	hasTitle  bool
	anchor    *htmlAnchor
	anchorBuf strings.Builder
}

func scanHTML(src string) htmlDocument {
	scanner := &htmlScanner{src: src}

	for scanner.pos < len(scanner.src) {
		if scanner.src[scanner.pos] == '<' {
			scanner.markup()

			continue
		}

		end := strings.IndexByte(scanner.src[scanner.pos:], '<')
		if end < 0 {
			end = len(scanner.src) - scanner.pos
		}

		scanner.text(scanner.src[scanner.pos : scanner.pos+end])
		scanner.pos += end
	}

	scanner.closeAnchor()

	return scanner.doc
}

func (s *htmlScanner) text(text string) {
	if s.anchor != nil {
		s.anchorBuf.WriteString(unescapeEntities(text))
	}
}

func (s *htmlScanner) closeAnchor() {
	if s.anchor == nil {
		return
	}

	s.anchor.text = s.anchorBuf.String()
	s.doc.anchors = append(s.doc.anchors, *s.anchor)
	s.anchor = nil
	s.anchorBuf.Reset()
}

func (s *htmlScanner) markup() {
	rest := s.src[s.pos:]
	second := byte(0)

	if len(rest) > 1 {
		second = rest[1]
	}

	switch {
	case strings.HasPrefix(rest, "<!--"):
		s.skipPast("-->", len("<!--"))
	case second == '!' || second == '?':
		s.skipPast(">", 1)
	case second == '/' && len(rest) > 2 && isASCIILetter(rest[2]):
		s.endTag()
	case second == '/':
		s.skipPast(">", 1)
	case isASCIILetter(second):
		s.startTag()
	default:
		s.text("<")
		s.pos++
	}
}

func (s *htmlScanner) skipPast(marker string, from int) {
	end := strings.Index(s.src[s.pos+from:], marker)
	if end < 0 {
		s.pos = len(s.src)

		return
	}

	s.pos += from + end + len(marker)
}

func isASCIILetter(char byte) bool {
	return char >= 'a' && char <= 'z' || char >= 'A' && char <= 'Z'
}

func (s *htmlScanner) readName() string {
	start := s.pos

	for s.pos < len(s.src) && !isHTMLSpace(s.src[s.pos]) && s.src[s.pos] != '/' && s.src[s.pos] != '>' {
		s.pos++
	}

	return strings.ToLower(s.src[start:s.pos])
}

func (s *htmlScanner) endTag() {
	s.pos += len("</")

	if name := s.readName(); name == "a" {
		s.closeAnchor()
	}

	s.skipPast(">", 0)
}

func (s *htmlScanner) startTag() {
	s.pos++
	name := s.readName()
	attributes := s.readAttributes()

	switch name {
	case "a":
		s.closeAnchor()
		s.anchor = &htmlAnchor{href: attributes["href"]}
	case "script":
		s.doc.scripts = append(s.doc.scripts, htmlScript{kind: attributes["type"], text: s.rawText("script")})
	case "title":
		text := s.rawText("title")
		if !s.hasTitle {
			s.hasTitle = true
			s.doc.title = unescapeEntities(text)
		}
	case "style", "textarea":
		s.rawText(name)
	}
}

// rawText consumes everything up to the closing tag of a raw text element and returns it.
func (s *htmlScanner) rawText(name string) string {
	start := s.pos

	for {
		index := strings.Index(s.src[s.pos:], "</")
		if index < 0 {
			s.pos = len(s.src)

			return s.src[start:]
		}

		s.pos += index
		candidate := s.src[s.pos+len("</"):]

		if len(candidate) >= len(name) && strings.EqualFold(candidate[:len(name)], name) {
			text := s.src[start:s.pos]
			s.skipPast(">", 0)

			return text
		}

		s.pos += len("</")
	}
}

func (s *htmlScanner) skipSpaces() {
	for s.pos < len(s.src) && isHTMLSpace(s.src[s.pos]) {
		s.pos++
	}
}

// readAttributes reads attributes up to the closing angle bracket. Names are lower-cased, the
// first of a repeated name wins and values are decoded.
func (s *htmlScanner) readAttributes() map[string]string {
	attributes := map[string]string{}

	for {
		s.skipSpaces()

		if s.pos >= len(s.src) {
			return attributes
		}

		switch s.src[s.pos] {
		case '>':
			s.pos++

			return attributes
		case '/':
			s.pos++

			continue
		}

		name, value := s.readAttribute()
		if _, seen := attributes[name]; !seen && name != "" {
			attributes[name] = value
		}
	}
}

func (s *htmlScanner) readAttribute() (string, string) { //nolint:gocritic // naming the results conflicts with nonamedreturns
	start := s.pos

	for s.pos < len(s.src) && !isHTMLSpace(s.src[s.pos]) && s.src[s.pos] != '=' && s.src[s.pos] != '>' && s.src[s.pos] != '/' {
		s.pos++
	}

	name := strings.ToLower(s.src[start:s.pos])

	if s.pos == start {
		s.pos++

		return "", ""
	}

	s.skipSpaces()

	if s.pos >= len(s.src) || s.src[s.pos] != '=' {
		return name, ""
	}

	s.pos++
	s.skipSpaces()

	return name, s.readValue()
}

func (s *htmlScanner) readValue() string {
	if s.pos >= len(s.src) {
		return ""
	}

	if quote := s.src[s.pos]; quote == '"' || quote == '\'' {
		s.pos++

		end := strings.IndexByte(s.src[s.pos:], quote)
		if end < 0 {
			end = len(s.src) - s.pos
		}

		value := s.src[s.pos : s.pos+end]
		s.pos += min(end+1, len(s.src)-s.pos)

		return unescapeEntities(value)
	}

	start := s.pos
	for s.pos < len(s.src) && !isHTMLSpace(s.src[s.pos]) && s.src[s.pos] != '>' {
		s.pos++
	}

	return unescapeEntities(s.src[start:s.pos])
}
