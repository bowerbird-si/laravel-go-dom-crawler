// Provenance: ported from symfony/dom-crawler v8.2.1 (MIT). See NOTICE.

package domcrawler

import "strings"

// SelectorExists reports whether at least one node matches selector, matching
// Symfony's CrawlerSelectorExists constraint.
func (c *Crawler) SelectorExists(selector string) (bool, error) {
	sub, err := c.Filter(selector)
	if err != nil {
		return false, err
	}
	return sub.Count() > 0, nil
}

// SelectorCount reports whether exactly count nodes match selector, matching
// Symfony's CrawlerSelectorCount constraint.
func (c *Crawler) SelectorCount(count int, selector string) (bool, error) {
	sub, err := c.Filter(selector)
	if err != nil {
		return false, err
	}
	return sub.Count() == count, nil
}

// SelectorTextSame reports whether the first node matching selector has
// normalized, trimmed text equal to expectedText, matching Symfony's
// CrawlerSelectorTextSame constraint.
func (c *Crawler) SelectorTextSame(selector, expectedText string) (bool, error) {
	sub, err := c.Filter(selector)
	if err != nil {
		return false, err
	}
	if sub.Count() == 0 {
		return false, nil
	}
	txt, err := sub.Text()
	if err != nil {
		return false, err
	}
	return expectedText == phpTrim(txt), nil
}

// SelectorTextContains reports whether the first node matching selector has
// normalized text containing expectedText, matching Symfony's
// CrawlerSelectorTextContains constraint.
func (c *Crawler) SelectorTextContains(selector, expectedText string) (bool, error) {
	sub, err := c.Filter(selector)
	if err != nil {
		return false, err
	}
	if sub.Count() == 0 {
		return false, nil
	}
	txt, err := sub.Text()
	if err != nil {
		return false, err
	}
	return strings.Contains(txt, expectedText), nil
}

// AnySelectorTextSame reports whether at least one node matching selector has
// normalized, trimmed text equal to expectedText, matching Symfony's
// CrawlerAnySelectorTextSame constraint.
func (c *Crawler) AnySelectorTextSame(selector, expectedText string) (bool, error) {
	sub, err := c.Filter(selector)
	if err != nil {
		return false, err
	}
	if sub.Count() == 0 {
		return false, nil
	}
	for i := range sub.Count() {
		txt, err := sub.Eq(i).Text()
		if err != nil {
			continue
		}
		if expectedText == phpTrim(txt) {
			return true, nil
		}
	}
	return false, nil
}

// AnySelectorTextContains reports whether at least one node matching selector
// has normalized text containing expectedText, matching Symfony's
// CrawlerAnySelectorTextContains constraint.
func (c *Crawler) AnySelectorTextContains(selector, expectedText string) (bool, error) {
	sub, err := c.Filter(selector)
	if err != nil {
		return false, err
	}
	if sub.Count() == 0 {
		return false, nil
	}
	for i := range sub.Count() {
		txt, err := sub.Eq(i).Text()
		if err != nil {
			continue
		}
		if strings.Contains(txt, expectedText) {
			return true, nil
		}
	}
	return false, nil
}

// SelectorAttributeValueSame reports whether the first node matching selector
// has trimmed attribute value equal to expectedValue, matching Symfony's
// CrawlerSelectorAttributeValueSame constraint: as `trim($crawler->attr($attribute) ?? ”)` reads
// it there, an attribute the node has not matches the empty string.
func (c *Crawler) SelectorAttributeValueSame(selector, attribute, expectedValue string) (bool, error) {
	sub, err := c.Filter(selector)
	if err != nil {
		return false, err
	}
	if sub.Count() == 0 {
		return false, nil
	}
	value, _, err := sub.Attr(attribute)
	if err != nil {
		return false, err
	}
	return expectedValue == phpTrim(value), nil
}
