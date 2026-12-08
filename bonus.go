package albertheijn

import (
	"context"
	"time"
	"unicode/utf8"
)

const (
	maxBonusCategoryLength = 200
	dateLayout             = "2006-01-02"
)

// Bonus reads the Bonus offers, readable without an account.
type Bonus struct {
	client *Client
}

// Periods returns the Bonus periods with their available section names and promotion types.
func (b Bonus) Periods(ctx context.Context) ([]*Object, error) {
	data, err := b.client.get(ctx, "/mobile-services/bonuspage/v3/metadata", NewObject(), false)
	if err != nil {
		return nil, err
	}

	return asObjects(valueOf(data, "periods"))
}

// Section returns the promotion groups of a Bonus category, which are not necessarily individually
// purchasable products. The date is YYYY-MM-DD; empty means today in Europe/Amsterdam.
func (b Bonus) Section(ctx context.Context, category, date string) (*Object, error) {
	if date == "" {
		date = amsterdamDate(b.client.core.clock.Now())
	}

	parsed, err := time.Parse(dateLayout, date)
	if err != nil || parsed.Format(dateLayout) != date || blank(category) || utf8.RuneCountInString(category) > maxBonusCategoryLength {
		return nil, invalidArgument("Supply a Bonus category from periods() and a valid YYYY-MM-DD date.")
	}

	return b.client.get(ctx, "/mobile-services/bonuspage/v2/section", obj(
		"application", "AHWEBSHOP", "date", date, "promotionType", "NATIONAL", "category", category,
	), false)
}

// amsterdamDate returns the calendar date at now in Europe/Amsterdam. The offset follows the EU
// rule (CEST between the last Sundays of March and October at 01:00 UTC) so it does not depend on
// a time zone database.
func amsterdamDate(now time.Time) string {
	utc := now.UTC()
	offset := time.Hour

	if utc.Unix() >= lastSundayMarch(utc.Year()).Unix() && utc.Unix() < lastSundayOctober(utc.Year()).Unix() {
		offset = 2 * time.Hour //nolint:mnd // CEST is UTC+2
	}

	return utc.Add(offset).Format(dateLayout)
}

func lastSundayMarch(year int) time.Time {
	return lastSunday(year, time.March)
}

func lastSundayOctober(year int) time.Time {
	return lastSunday(year, time.October)
}

func lastSunday(year int, month time.Month) time.Time {
	last := time.Date(year, month+1, 0, 1, 0, 0, 0, time.UTC)

	return last.AddDate(0, 0, -int(last.Weekday()))
}
