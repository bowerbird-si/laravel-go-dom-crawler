package cssselector_test

import (
	"fmt"

	"github.com/bowerbird-si/laravel-go-dom-crawler/cssselector"
)

func ExampleConverter_ToXPath() {
	converter := cssselector.NewHTMLConverter()
	xpath, err := converter.ToXPath("div.card > a[href^='https://example.com']")
	if err != nil {
		panic(err)
	}
	fmt.Println(xpath)
	// Output: descendant-or-self::div[@class and contains(concat(' ', normalize-space(@class), ' '), ' card ')]/a[@href and starts-with(@href, 'https://example.com')]
}
