package handlers

import (
	"testing"

	"github.com/google/uuid"
	"github.com/tiagofur/solennix-backend/internal/models"
)

func TestShoppingListItemsMergesRecipeAndSupplies(t *testing.T) {
	cake, cookies := uuid.New(), uuid.New()
	flour, oven, candles := uuid.New(), uuid.New(), uuid.New()
	ingredient, equipment := "ingredient", "equipment"

	items := shoppingListItems(
		[]models.EventProduct{{ProductID: cake, Quantity: 2}, {ProductID: cookies, Quantity: 10}},
		[]models.ProductIngredient{
			{ProductID: cake, InventoryID: flour, QuantityRequired: 1.5, Type: &ingredient},
			{ProductID: cookies, InventoryID: flour, QuantityRequired: 0.1, Type: &ingredient},
			{ProductID: cake, InventoryID: oven, QuantityRequired: 1, Type: &equipment},
		},
		[]models.EventSupply{{InventoryID: candles, Quantity: 300}, {InventoryID: flour, Quantity: 1}},
	)

	if len(items) != 2 {
		t.Fatalf("items = %+v, want flour and candles", items)
	}
	if items[0].InventoryID != flour || items[0].QuantityRequired != 5 {
		t.Errorf("flour = %+v, want 5", items[0])
	}
	if items[1].InventoryID != candles || items[1].QuantityRequired != 300 {
		t.Errorf("candles = %+v, want 300", items[1])
	}
}

func TestValidateEventProductRejectsDiscountAbovePrice(t *testing.T) {
	if err := ValidateEventProduct(&models.EventProduct{Quantity: 1, UnitPrice: 100, Discount: 100}); err != nil {
		t.Errorf("full discount should be valid: %v", err)
	}
	if err := ValidateEventProduct(&models.EventProduct{Quantity: 1, UnitPrice: 100, Discount: 101}); err == nil {
		t.Error("discount above the price should be rejected")
	}
}
