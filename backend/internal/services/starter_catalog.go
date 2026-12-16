package services

// Starter catalogs (onboarding): a small, editable set of example products per
// business vertical so a new organizer never starts from an empty catalog and
// can build a first quote in minutes. Single source for web, iOS and Android.

// StarterVertical identifies a business vertical.
type StarterVertical string

const (
	VerticalCatering   StarterVertical = "catering"
	VerticalDecoration StarterVertical = "decoration"
	VerticalKidsParty  StarterVertical = "kids_party"
	VerticalWedding    StarterVertical = "wedding_planner"
	VerticalGeneral    StarterVertical = "general"
)

// StarterProduct is one example product. PriceMXN is a reference price; it is
// only applied when the organizer's currency is MXN (see StarterPrice).
type StarterProduct struct {
	NameES, NameEN         string
	CategoryES, CategoryEN string
	PriceMXN               float64
}

type starterCatalog struct {
	Vertical      StarterVertical
	LabelES       string
	LabelEN       string
	DescriptionES string
	DescriptionEN string
	Products      []StarterProduct
}

// starterCatalogs is ordered as shown to the user. Keep each catalog at 6
// products: well under the Free plan caps (15 products / 20 catalog items).
var starterCatalogs = []starterCatalog{
	{
		Vertical: VerticalCatering, LabelES: "Banquetes y catering", LabelEN: "Catering",
		DescriptionES: "Menús por persona, bebidas y servicio de meseros.",
		DescriptionEN: "Per-person menus, drinks and waiting staff.",
		Products: []StarterProduct{
			{"Menú 3 tiempos (por persona)", "3-course menu (per person)", "Menús", "Menus", 450},
			{"Taquiza (por persona)", "Taco bar (per person)", "Menús", "Menus", 220},
			{"Canapés (por persona)", "Canapés (per person)", "Entradas", "Starters", 120},
			{"Barra de bebidas sin alcohol (por persona)", "Soft drinks bar (per person)", "Bebidas", "Drinks", 80},
			{"Mesero (por evento)", "Waiter (per event)", "Personal", "Staff", 900},
			{"Pastel (por persona)", "Cake (per person)", "Postres", "Desserts", 60},
		},
	},
	{
		Vertical: VerticalDecoration, LabelES: "Decoración", LabelEN: "Decoration",
		DescriptionES: "Centros de mesa, arcos de globos y mobiliario.",
		DescriptionEN: "Centerpieces, balloon arches and furniture.",
		Products: []StarterProduct{
			{"Centro de mesa", "Centerpiece", "Mesas", "Tables", 350},
			{"Arco de globos", "Balloon arch", "Globos", "Balloons", 1800},
			{"Mesa de dulces decorada", "Decorated candy table", "Montajes", "Setups", 2500},
			{"Backdrop / muro de fotos", "Photo backdrop", "Montajes", "Setups", 3000},
			{"Mantelería (por mesa)", "Table linens (per table)", "Mesas", "Tables", 150},
			{"Montaje y desmontaje", "Setup and teardown", "Servicios", "Services", 1500},
		},
	},
	{
		Vertical: VerticalKidsParty, LabelES: "Fiestas infantiles", LabelEN: "Kids' parties",
		DescriptionES: "Paquetes, inflables, animación y piñatas.",
		DescriptionEN: "Packages, bounce houses, entertainers and piñatas.",
		Products: []StarterProduct{
			{"Paquete básico (20 niños)", "Basic package (20 kids)", "Paquetes", "Packages", 4500},
			{"Inflable (5 horas)", "Bounce house (5 hours)", "Juegos", "Games", 1200},
			{"Animador / show infantil", "Kids' entertainer", "Animación", "Entertainment", 1800},
			{"Piñata", "Piñata", "Extras", "Extras", 450},
			{"Bolsitas de dulces (por niño)", "Candy bags (per kid)", "Extras", "Extras", 45},
			{"Mesa de postres temática", "Themed dessert table", "Montajes", "Setups", 2200},
		},
	},
	{
		Vertical: VerticalWedding, LabelES: "Bodas y XV años", LabelEN: "Weddings & quinceañeras",
		DescriptionES: "Coordinación, ceremonia, ambientación y música.",
		DescriptionEN: "Coordination, ceremony, styling and music.",
		Products: []StarterProduct{
			{"Coordinación del día del evento", "Day-of coordination", "Coordinación", "Coordination", 12000},
			{"Montaje de ceremonia", "Ceremony setup", "Ceremonia", "Ceremony", 8000},
			{"Ramo de novia / quinceañera", "Bridal / quinceañera bouquet", "Flores", "Flowers", 1500},
			{"Iluminación ambiental", "Ambient lighting", "Ambientación", "Styling", 5000},
			{"DJ (5 horas)", "DJ (5 hours)", "Música", "Music", 7000},
			{"Pista de baile", "Dance floor", "Mobiliario", "Furniture", 4500},
		},
	},
	{
		Vertical: VerticalGeneral, LabelES: "Otro tipo de eventos", LabelEN: "Other events",
		DescriptionES: "Un punto de partida genérico para cualquier servicio.",
		DescriptionEN: "A generic starting point for any service.",
		Products: []StarterProduct{
			{"Paquete básico", "Basic package", "Paquetes", "Packages", 5000},
			{"Paquete premium", "Premium package", "Paquetes", "Packages", 9000},
			{"Hora extra", "Extra hour", "Extras", "Extras", 800},
			{"Traslado / flete", "Delivery", "Servicios", "Services", 600},
			{"Montaje y desmontaje", "Setup and teardown", "Servicios", "Services", 1200},
			{"Personal adicional (por persona)", "Additional staff (per person)", "Personal", "Staff", 700},
		},
	},
}

// StarterCatalogView is the localized catalog returned to clients.
type StarterCatalogView struct {
	Vertical    StarterVertical      `json:"vertical"`
	Label       string               `json:"label"`
	Description string               `json:"description"`
	Products    []StarterProductView `json:"products"`
}

// StarterProductView is a localized example product with the price that will
// be applied for the organizer's currency.
type StarterProductView struct {
	Name      string  `json:"name"`
	Category  string  `json:"category"`
	BasePrice float64 `json:"base_price"`
}

// StarterPrice returns the reference price for MXN organizers and 0 for any
// other currency: converting would invent prices the organizer never set.
func StarterPrice(p StarterProduct, currency string) float64 {
	if StarterPricesApply(currency) {
		return p.PriceMXN
	}
	return 0
}

// StarterPricesApply reports whether reference prices are filled in for the
// given currency (MXN only).
func StarterPricesApply(currency string) bool {
	return currency == "" || currency == "MXN"
}

func localizeStarterCatalog(c starterCatalog, locale, currency string) StarterCatalogView {
	view := StarterCatalogView{Vertical: c.Vertical, Label: c.LabelES, Description: c.DescriptionES}
	if locale == "en" {
		view.Label, view.Description = c.LabelEN, c.DescriptionEN
	}
	for _, p := range c.Products {
		pv := StarterProductView{Name: p.NameES, Category: p.CategoryES, BasePrice: StarterPrice(p, currency)}
		if locale == "en" {
			pv.Name, pv.Category = p.NameEN, p.CategoryEN
		}
		view.Products = append(view.Products, pv)
	}
	return view
}

// StarterCatalogs returns every catalog localized for locale ("es"/"en") with
// prices for currency.
func StarterCatalogs(locale, currency string) []StarterCatalogView {
	out := make([]StarterCatalogView, 0, len(starterCatalogs))
	for _, c := range starterCatalogs {
		out = append(out, localizeStarterCatalog(c, locale, currency))
	}
	return out
}

// StarterCatalogFor returns one localized catalog, or false if the vertical is
// unknown.
func StarterCatalogFor(vertical StarterVertical, locale, currency string) (StarterCatalogView, bool) {
	for _, c := range starterCatalogs {
		if c.Vertical == vertical {
			return localizeStarterCatalog(c, locale, currency), true
		}
	}
	return StarterCatalogView{}, false
}
