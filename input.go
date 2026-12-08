package albertheijn

import (
	"math"
	"regexp"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"
)

// maxGraphQLInt is the largest value of AH's Int type. Ids and offsets above it are rejected before
// any request is made.
const maxGraphQLInt = math.MaxInt32

var (
	postalCodePattern = regexp.MustCompile(`^[1-9]\d{3}\s?[A-Za-z]{2}$`)
	tokenPattern      = regexp.MustCompile(`^[A-Z][A-Z0-9_]{0,49}$`)
)

// checkID validates a positive id that fits AH's Int type.
func checkID(id int, what string) error {
	if id < 1 || id > maxGraphQLInt {
		return invalidArgument(what + " must be a positive integer.")
	}

	return nil
}

// checkIDs validates a list of 1 to max positive ids and returns it without duplicates, keeping the
// input order.
func checkIDs(ids []int, what string, limit int) ([]int, error) {
	if len(ids) == 0 || len(ids) > limit {
		return nil, invalidArgument("Supply a list of 1 to " + strconv.Itoa(limit) + " " + what + ".")
	}

	seen := make(map[int]struct{}, len(ids))
	distinct := make([]int, 0, len(ids))

	for _, id := range ids {
		if id < 1 || id > maxGraphQLInt {
			return nil, invalidArgument(what + " must be positive integers.")
		}

		if _, duplicate := seen[id]; !duplicate {
			seen[id] = struct{}{}

			distinct = append(distinct, id)
		}
	}

	return distinct, nil
}

// checkText validates text that is not blank and at most limit characters long.
func checkText(value, what string, limit int) error {
	if blank(value) || utf8.RuneCountInString(value) > limit {
		return invalidArgument(what + " must be 1 to " + strconv.Itoa(limit) + " characters.")
	}

	return nil
}

// checkRange validates that value is within 1 and maximum.
func checkRange(value, maximum int, what string) error {
	if value < 1 || value > maximum {
		return invalidArgument(what + " must be between 1 and " + strconv.Itoa(maximum) + ".")
	}

	return nil
}

// checkOffset validates a zero-based offset or page number that fits AH's Int type.
func checkOffset(value int, what string) error {
	if value < 0 || value > maxGraphQLInt {
		return invalidArgument(what + " must be 0 or more.")
	}

	return nil
}

// checkPostalCode validates a Dutch postal code and returns it as "1012JS".
func checkPostalCode(value string) (string, error) {
	if !postalCodePattern.MatchString(value) {
		return "", invalidArgument("Supply a Dutch postal code such as 1012 JS.")
	}

	return strings.ToUpper(strings.ReplaceAll(value, " ", "")), nil
}

// checkDate validates a calendar date in YYYY-MM-DD form.
func checkDate(value, what string) error {
	parsed, err := time.Parse(dateLayout, value)
	if err != nil || parsed.Format(dateLayout) != value {
		return invalidArgument(what + " must be a valid YYYY-MM-DD date.")
	}

	return nil
}

// checkToken validates an upper-case enum-style token such as NATIONAL.
func checkToken(value, what string) error {
	if !tokenPattern.MatchString(value) {
		return invalidArgument(what + " must be an upper-case token such as NATIONAL.")
	}

	return nil
}
