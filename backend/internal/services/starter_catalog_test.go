package services

import (
	"testing"

	"github.com/stretchr/testify/assert"
)

func TestStarterCatalogs_AreCompleteAndWithinFreePlan(t *testing.T) {
	seen := map[StarterVertical]bool{}
	for _, c := range starterCatalogs {
		assert.False(t, seen[c.Vertical], "duplicate vertical %s", c.Vertical)
		seen[c.Vertical] = true
		assert.NotEmpty(t, c.LabelES)
		assert.NotEmpty(t, c.LabelEN)
		// Free plan: 15 products / 20 catalog items.
		assert.LessOrEqual(t, len(c.Products), 15)
		assert.GreaterOrEqual(t, len(c.Products), 3)
		names := map[string]bool{}
		for _, p := range c.Products {
			assert.NotEmpty(t, p.NameES)
			assert.NotEmpty(t, p.NameEN)
			assert.NotEmpty(t, p.CategoryES)
			assert.NotEmpty(t, p.CategoryEN)
			assert.Greater(t, p.PriceMXN, 0.0)
			assert.False(t, names[p.NameES], "duplicate product %q in %s", p.NameES, c.Vertical)
			names[p.NameES] = true
		}
	}
}

func TestStarterCatalogFor_LocalizesAndAppliesCurrencyRule(t *testing.T) {
	es, ok := StarterCatalogFor(VerticalKidsParty, "es", "MXN")
	assert.True(t, ok)
	assert.Equal(t, "Fiestas infantiles", es.Label)
	assert.Greater(t, es.Products[0].BasePrice, 0.0)

	en, ok := StarterCatalogFor(VerticalKidsParty, "en", "USD")
	assert.True(t, ok)
	assert.Equal(t, "Kids' parties", en.Label)
	assert.Zero(t, en.Products[0].BasePrice)

	_, ok = StarterCatalogFor("unknown", "es", "MXN")
	assert.False(t, ok)
}
