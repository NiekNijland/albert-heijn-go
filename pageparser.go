package albertheijn

import (
	"math"
	"regexp"
	"strconv"
	"strings"
)

const (
	flightPrefix   = "self.__next_f.push("
	pageJSONDepth  = 128
	challengeTitle = "access denied|just a moment|captcha|robot"
)

var (
	challengePattern = regexp.MustCompile(`(?i)` + challengeTitle)
	productPattern   = regexp.MustCompile(`/producten/product/wi(\d+)`)
	categoryPattern  = regexp.MustCompile(`^/producten/(\d+)/([^/?]+)$`)
	linkPattern      = regexp.MustCompile(`^/(?:producten|allerhande|bonus|winkels)(?:/|\?|$)`)
)

// categoryKeys are the only keys of a taxonomy node that are kept.
var categoryKeys = map[string]struct{}{ //nolint:gochecknoglobals // immutable lookup table
	"id": {}, "name": {}, "slug": {}, "parents": {}, "children": {}, "totalProductCount": {}, "topLevelImage": {},
}

// PageResult is the parsed content of a public www.ah.nl page.
type PageResult struct {
	// URL is the final URL of the page after redirects.
	URL string `json:"url"`
	// Title is the page title.
	Title string `json:"title"`
	// Categories are taxonomy nodes with AH's key order, from the page data and from category links.
	Categories []*Object `json:"categories"`
	// ProductIDs are the ids of products on the page.
	ProductIDs []int `json:"productIds"`
	// Recipes are schema.org Recipe objects with AH's key order.
	Recipes []*Object `json:"recipes"`
	// Links are the catalogue, recipe, Bonus and store links of the page.
	Links []string `json:"links"`
}

// MarshalJSON encodes the result with non-nil collections.
func (r PageResult) MarshalJSON() ([]byte, error) {
	type plain PageResult

	if r.Categories == nil {
		r.Categories = []*Object{}
	}

	if r.ProductIDs == nil {
		r.ProductIDs = []int{}
	}

	if r.Recipes == nil {
		r.Recipes = []*Object{}
	}

	if r.Links == nil {
		r.Links = []string{}
	}

	return marshalPlain(plain(r))
}

// pageCollector gathers results in insertion order with de-duplication.
type pageCollector struct {
	categoryOrder []int
	categories    map[int]*Object
	productOrder  []int
	products      map[int]struct{}
	recipes       []*Object
}

func newPageCollector() *pageCollector {
	return &pageCollector{categories: map[int]*Object{}, products: map[int]struct{}{}}
}

func (c *pageCollector) setCategory(id int, node *Object, overwrite bool) {
	if _, exists := c.categories[id]; !exists {
		c.categoryOrder = append(c.categoryOrder, id)
	} else if !overwrite {
		return
	}

	c.categories[id] = node
}

func (c *pageCollector) addProduct(id int) {
	if _, exists := c.products[id]; !exists {
		c.products[id] = struct{}{}
		c.productOrder = append(c.productOrder, id)
	}
}

// collect walks decoded JSON for taxonomy nodes, product ids and recipes.
func (c *pageCollector) collect(value any) {
	switch typed := value.(type) {
	case []any:
		for _, child := range typed {
			c.collect(child)
		}
	case *Object:
		c.inspect(typed)

		for _, key := range typed.keys {
			c.collect(typed.values[key])
		}
	}
}

func (c *pageCollector) inspect(node *Object) {
	typename, _ := valueOf(node, "__typename").(string)
	id, hasID := valueOf(node, "id").(int64)

	if (typename == "ProductTaxonomy" || typename == "SearchTaxonomy") && hasID {
		if _, hasName := valueOf(node, "name").(string); hasName {
			c.setCategory(int(id), filterKeys(node), true)
		}
	}

	if typename == "Product" && hasID && id > 0 {
		c.addProduct(int(id))
	}

	if kind, _ := valueOf(node, "@type").(string); kind == "Recipe" {
		c.recipes = append(c.recipes, node)
	}
}

func filterKeys(node *Object) *Object {
	filtered := NewObject()

	for _, key := range node.keys {
		if _, keep := categoryKeys[key]; keep {
			filtered.Set(key, node.values[key])
		}
	}

	return filtered
}

// ParsePage reads a public AH page without executing anything: JSON-LD scripts and React Flight
// chunks are decoded as data, anchors are read for links, product ids and category links. A
// challenge page (title like "Access Denied") gives ReasonAccessDenied, malformed embedded JSON
// gives ReasonInvalidResponse. The URL of the result is left empty.
func ParsePage(page string) (PageResult, error) {
	doc := scanHTML(page)

	title := phpTrim(doc.title)
	if title == "" || challengePattern.MatchString(title) {
		return PageResult{}, &Error{Reason: ReasonAccessDenied, Message: "AH returned an access challenge instead of a catalogue page."}
	}

	collector := newPageCollector()

	flight, err := collectScripts(doc.scripts, collector)
	if err != nil {
		return PageResult{}, err
	}

	collectFlight(flight, collector)

	links := newLinkSet()

	for _, anchor := range doc.anchors {
		collectAnchor(anchor, collector, links)
	}

	return collector.result(title, links.order), nil
}

func collectScripts(scripts []htmlScript, collector *pageCollector) (string, error) {
	var flight strings.Builder

	for _, script := range scripts {
		if script.kind == "application/ld+json" {
			value, err := decodeJSON(script.text, pageJSONDepth)
			if err != nil {
				return "", malformed(false)
			}

			collector.collect(value)
		}

		text := strings.TrimRight(phpTrim(script.text), ";")
		if !strings.HasPrefix(text, flightPrefix) || !strings.HasSuffix(text, ")") {
			continue
		}

		chunk, err := decodeJSON(text[len(flightPrefix):len(text)-1], pageJSONDepth)
		if err != nil {
			return "", malformed(false)
		}

		if list, ok := chunk.([]any); ok && len(list) > 1 && list[0] == int64(1) {
			if payload, isString := list[1].(string); isString {
				flight.WriteString(payload)
			}
		}
	}

	return flight.String(), nil
}

func collectFlight(flight string, collector *pageCollector) {
	for line := range strings.SplitSeq(flight, "\n") {
		payload, ok := flightPayload(line)
		if !ok {
			continue
		}

		if value, err := decodeJSON(payload, pageJSONDepth); err == nil {
			collector.collect(value)
		}
	}
}

// flightPayload matches ^[a-f0-9]+:([\[{].*)$ and returns the group.
func flightPayload(line string) (string, bool) {
	index := 0

	for index < len(line) && (line[index] >= '0' && line[index] <= '9' || line[index] >= 'a' && line[index] <= 'f') {
		index++
	}

	if index == 0 || index+1 >= len(line) || line[index] != ':' {
		return "", false
	}

	if first := line[index+1]; first != '[' && first != '{' {
		return "", false
	}

	return line[index+1:], true
}

type linkSet struct {
	seen  map[string]struct{}
	order []string
}

func newLinkSet() *linkSet {
	return &linkSet{seen: map[string]struct{}{}}
}

func (l *linkSet) add(href string) {
	if _, exists := l.seen[href]; !exists {
		l.seen[href] = struct{}{}
		l.order = append(l.order, href)
	}
}

func collectAnchor(anchor htmlAnchor, collector *pageCollector, links *linkSet) {
	href := anchor.href

	if linkPattern.MatchString(href) {
		links.add(href)
	}

	if match := productPattern.FindStringSubmatch(href); match != nil {
		collector.addProduct(saturatingInt(match[1]))
	}

	if match := categoryPattern.FindStringSubmatch(href); match != nil {
		id := saturatingInt(match[1])
		collector.setCategory(id, obj("id", int64(id), "name", phpTrim(anchor.text), "slug", match[2]), false)
	}
}

func saturatingInt(digits string) int {
	number, err := strconv.ParseInt(digits, 10, 64)
	if err != nil {
		return math.MaxInt64
	}

	return int(number)
}

func (c *pageCollector) result(title string, links []string) PageResult {
	categories := make([]*Object, 0, len(c.categoryOrder))
	for _, id := range c.categoryOrder {
		categories = append(categories, c.categories[id])
	}

	products := make([]int, 0, len(c.productOrder))
	products = append(products, c.productOrder...)

	recipes := c.recipes
	if recipes == nil {
		recipes = []*Object{}
	}

	if links == nil {
		links = []string{}
	}

	return PageResult{Title: title, Categories: categories, ProductIDs: products, Recipes: recipes, Links: links}
}
