package albertheijn

import (
	"context"
	"regexp"
)

var promotionIDPattern = regexp.MustCompile(`^[A-Za-z0-9_-]{1,100}$`)

// BonusPromotionOptions select Bonus promotions. The zero value lists all promotions of the
// current week.
type BonusPromotionOptions struct {
	// GroupID selects one promotion group, such as "821736", and returns its products. It cannot
	// be combined with Spotlight.
	GroupID string
	// PeriodStart and PeriodEnd, YYYY-MM-DD, select a period. Each may be given alone.
	PeriodStart string
	PeriodEnd   string
	// Spotlight selects only the promotions of the Bonus folder.
	Spotlight bool
	// PromotionType keeps one type, for example NATIONAL for the AH Bonus page, ETOS or GALL.
	PromotionType string
	// SegmentType keeps one segment, for example AH.
	SegmentType string
}

// Validate checks the options and returns an Error with ReasonInvalidArgument when one is invalid.
func (o BonusPromotionOptions) Validate() error {
	if o.GroupID != "" && !promotionIDPattern.MatchString(o.GroupID) {
		return invalidArgument("A Bonus promotion ID is letters, digits, \"_\" or \"-\", up to 100 characters.")
	}

	if err := o.validatePeriod(); err != nil {
		return err
	}

	for _, token := range []struct{ value, what string }{{o.PromotionType, "promotionType"}, {o.SegmentType, "segmentType"}} {
		if token.value == "" {
			continue
		}

		if err := checkToken(token.value, token.what); err != nil {
			return err
		}
	}

	if o.GroupID != "" && o.Spotlight {
		return invalidArgument("A promotion ID cannot be combined with spotlight.")
	}

	return nil
}

func (o BonusPromotionOptions) validatePeriod() error {
	for _, date := range []struct{ value, what string }{{o.PeriodStart, "periodStart"}, {o.PeriodEnd, "periodEnd"}} {
		if date.value == "" {
			continue
		}

		if err := checkDate(date.value, date.what); err != nil {
			return err
		}
	}

	if o.PeriodStart != "" && o.PeriodEnd != "" && o.PeriodStart > o.PeriodEnd {
		return invalidArgument("periodStart must not be after periodEnd.")
	}

	return nil
}

func (o BonusPromotionOptions) input() *Object {
	input := NewObject()

	if o.GroupID != "" {
		input.Set("id", o.GroupID)
	}

	if o.PeriodStart != "" {
		input.Set("periodStart", o.PeriodStart)
	}

	if o.PeriodEnd != "" {
		input.Set("periodEnd", o.PeriodEnd)
	}

	if o.Spotlight {
		input.Set("spotlight", true)
	}

	if o.PromotionType != "" {
		input.Set("promotionType", o.PromotionType)
	}

	if o.SegmentType != "" {
		input.Set("segmentType", o.SegmentType)
	}

	return input
}

// Promotions returns the Bonus promotions as AH's JSON list. The whole week, including the ETOS
// and Gall & Gall offers, comes in one response. With a GroupID the list holds that group with
// its products.
func (b Bonus) Promotions(ctx context.Context, options BonusPromotionOptions) ([]*Object, error) {
	if err := options.Validate(); err != nil {
		return nil, err
	}

	document := bonusPromotionsDocument
	if options.GroupID != "" {
		document = bonusGroupDocument
	}

	root, err := b.client.root(ctx, document, obj("i", options.input()), "bonusPromotions")
	if err != nil {
		return nil, err
	}

	return asObjects(root)
}

// Categories returns the Bonus categories: a list of id, title, untranslatedTitle, type and images.
func (b Bonus) Categories(ctx context.Context) ([]*Object, error) {
	root, err := b.client.root(ctx, bonusCategoriesDocument, obj("i", NewObject()), "bonusCategories")
	if err != nil {
		return nil, err
	}

	return asObjects(root)
}
