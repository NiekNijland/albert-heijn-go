package albertheijn

// The GraphQL documents below are copied verbatim from the live-verified documents of AH's API
// and are part of the contract: do not reformat, trim or recompose them. AH rejects documents that
// were composed from partial field lists.
const (
	productDetailDocument = `query ProductDetail($productId: Int!) {
  product(id: $productId) {
    id hqId title brand category summary highlights highlight additionalInformation
    icons salesUnitSize webPath ageCheck privateLabel isSponsored isSample minBestBeforeDays
    isDeactivated isMedicine isMedicalDevice shopType
    priceV2 {
      now { amount formattedV2 }
      was { amount }
      unitInfo { description price { amount formattedV2 } }
      discount { segmentId description type promotionType segmentType subtitle wasPriceVisible productCount multipleItemPromotion smartLabel }
      promotionLabel { tiers { mechanism description } }
    }
    availability { isOrderable isVisible availabilityLabel maxUnits online { status } offline { status } unavailableForOrder { status availableFrom } }
    imagePack { small { url width height } medium { url width height } large { url width height } }
    taxonomyPath { id name slugifiedName active }
    tradeItem {
      gtin gln
      contents { netContents servingSize drainedWeight servingsPerPackage statement eMark }
      ingredients { statement nonfoodIngredientStatement allergens { list contains mayContain freeFrom } }
      nutritions { basisQuantity basisQuantityDescription servingSize servingSizeDescription preparationState dailyValueIntakeReference nutrients { type name value superscript dailyValue } }
      storage { lifeSpan }
      origin { provenance }
      usage { ageDescription servingSuggestion precautions }
      contact { name address }
      marketing { description }
    }
  }
}`

	productTradeItemDocument = `query ProductTradeItem($productId: Int!) {
  product(id: $productId) {
    tradeItem {
      gtin gln
      contents { netContents servingSize drainedWeight servingsPerPackage statement eMark }
      ingredients { statement nonfoodIngredientStatement allergens { list contains mayContain freeFrom } }
      nutritions { basisQuantity basisQuantityDescription servingSize servingSizeDescription preparationState dailyValueIntakeReference nutrients { type name value superscript dailyValue } }
      storage { lifeSpan }
      origin { provenance }
      usage { ageDescription servingSuggestion precautions }
      contact { name address }
      marketing { description }
    }
  }
}`

	productCrossSellsDocument = `query ProductCrossSells($productId: Int!, $limit: Int!, $offset: Int!) {
  productCrossSellsV2(input: {productId: $productId, limit: $limit, offset: $offset}) {
    model { name version }
    products { id title brand salesUnitSize priceV2 { now { amount } was { amount } } availability { isOrderable } }
  }
}`

	productAlternativesDocument = `query ProductAlternatives($productId: Int!, $size: PageSize!) {
  productAlternatives(id: $productId, size: $size) {
    products { id title brand salesUnitSize priceV2 { now { amount } was { amount } discount { description } } availability { isOrderable } }
  }
}`

	productOtherSortsDocument = `query ProductOtherSorts($productId: Int!) {
  productOtherSorts(id: $productId) { id title salesUnitSize }
}`

	productConvertIDDocument = `query ProductConvertId($sourceId: Int!) {
  productConvertId(sourceId: $sourceId)
}`

	recipeSearchDocument = `query RecipeSearch($text: String, $start: Int, $size: PageSize, $filters: [RecipeSearchQueryFilter!], $sortBy: RecipeSearchSortOption, $sortOrder: RecipeSortOrderOption) {
  recipeSearchV2(searchText: $text, start: $start, size: $size, filters: $filters, sortBy: $sortBy, sortOrder: $sortOrder) {
    page { total hasNextPage }
    correctedSearchTerm
    filters { label name filters { name label group count selected } }
    result {
      id title slug alternateTitle diet courses publishedAt modifiedAt
      time { cook oven wait } rating { count average }
      images { rendition url width height }
      serving { number servingType min max scale isChangeable }
      nutrition { energy { name value unit } carbohydrates { name value unit } sugar { name value unit } sodium { name value unit } protein { name value unit } fat { name value unit } saturatedFat { name value unit } fibers { name value unit } }
      nutriScore author { origin { type hostName url } } flags tags { key value } matchedIngredientsNumber
    }
  }
}`

	recipeDetailDocument = `query RecipeDetail($id: Int!) {
  recipe(id: $id) {
    id title alternateTitle description href slugifiedTitle publishedAt modifiedAt
    cookTime ovenTime waitTime spiciness
    servings { number servingType min max scale isChangeable }
    ingredients { id name { singular plural } quantity quantityUnit { singular plural } text servingsScale curatedBonus }
    preparation { steps summary }
    nutritions { energy { name value unit } carbohydrates { name value unit } sugar { name value unit } sodium { name value unit } protein { name value unit } fat { name value unit } saturatedFat { name value unit } fibers { name value unit } }
    nutriScore rating { count average }
    courses cuisines classifications flags tags { key value }
    images { rendition url width height }
    author { origin { type hostName url } }
    tips { type value }
    kitchenAppliances { name quantity scalable text }
    magazines { title date number issueSlug type }
    meta { title description }
    videos { preparation { id title href duration } }
  }
}`

	recipeSuggestionsDocument = `query RecipeAutoSuggestions($query: String!) {
  recipeAutoSuggestions(query: $query)
}`

	recipeRelatedDocument = `query RecipesRelated($recipeId: Int!) {
  recipesRelatedToRecipe(recipeId: $recipeId) { id title }
}`

	recipesForProductDocument = `query RecipesForProduct($productId: Int!) {
  recipeSuggestionsForProductId(productId: $productId) { id title }
}`

	recipeShoppableDocument = `query RecipeShoppable($o: RecipeProductSuggestionV2Input!) {
  recipeProductSuggestionsV2(options: $o) {
    index optional
    ingredient { id name quantityFloat quantityUnit additionalInfo completeText rawIngredientText description { singular plural } }
    productSuggestion { id quantity proposer product { id title brand salesUnitSize priceV2 { now { amount } was { amount } } } }
  }
}`

	topLevelTaxonomiesDocument = `query TopLevelTaxonomies {
  productTopLevelTaxonomies { id name slug }
}`

	taxonomyByIDDocument = `query Tax($id: Int!) { productTaxonomyById(id: $id) { id name slug active ageCheck totalProductCount topLevelImage parents children } }`

	taxonomyByNameDocument = `query TaxByName($slug: String!) { productTaxonomyByName(slugifiedName: $slug) { id name slug active ageCheck totalProductCount topLevelImage parents children } }`

	taxonomyPathDocument = `query TaxPath($productIds: [Int!]!) { productTaxonomyPath(productIds: $productIds) { id name slugifiedName active } }`

	bonusCategoriesDocument = `query BonusCategories($i: PromotionSearchInput) {
  bonusCategories(input: $i) { id title untranslatedTitle type images { url width height } }
}`

	bonusPromotionsDocument = `query BonusPromos($i: PromotionSearchInput) {
  bonusPromotions(input: $i) {
    id hqId title subtitle segmentType promotionType exampleText extraDescriptions productCount category
    periodStart periodEnd periodDescription storeOnly webPath singleProductPromotion
    price { now { amount } was { amount } label } images { url title width height } legacyBonusMechanism productIds
    promotionLabels { topText centerText bottomText }
  }
}`

	bonusGroupDocument = `query BonusGroup($i: PromotionSearchInput) {
  bonusPromotions(input: $i) {
    id title productCount promotionLabels { topText centerText bottomText }
    products { id title brand salesUnitSize icons availability { isOrderable }
      priceV2 { now { amount } was { amount } discount { description promotionType segmentType } promotionLabel { tiers { mechanism description } } } }
  }
}`

	storesSearchDocument = `query StoresSearch($f: StoresFilterInput, $l: Int, $s: Int) {
  storesSearch(filter: $f, limit: $l, start: $s) {
    pageInfo { total hasNextPage }
    result {
      id name phone storeType distance
      address { street houseNumber houseNumberExtra postalCode city countryCode }
      geoLocation { latitude longitude }
      services { code description shortDescription }
      openingDays { dayName date type openingHour { openFrom openUntil } }
    }
    aggregation { storeTypes { type count } }
  }
}`

	storeDocument = `query StoresInformation($id: Int!) {
  storesInformation(id: $id) {
    id name phone storeType distance
    address { street houseNumber houseNumberExtra postalCode city countryCode }
    geoLocation { latitude longitude }
    services { code description shortDescription }
    openingDays { dayName date type openingHour { openFrom openUntil } }
  }
}`

	storeLocationsDocument = `query StoresGeoLocationSuggestions($search: String!) {
  storesGeoLocationSuggestions(search: $search) { description match { position length } geoLocation { latitude longitude } }
}`

	addressSearchDocument = `query Addr($a: AddressPartialInput!) {
  addressSearch(address: $a) { isComplete isValid isDeliveryAvailable address { street houseNumber houseNumberExtra postalCode city countryCode } }
}`

	deliverySlotsDocument = `query Slots($a: MemberAddressInput!) {
  orderDeliverySlots(address: $a) {
    date dateFormatted isFullyBooked
    slots { startTime startTimeFormatted endTime endTimeFormatted day isFullyBooked shiftCode serviceCharge { price { amount } defaultPrice { amount } } }
  }
}`

	searchSuggestionsDocument = `query SearchSuggestions($query: String!) {
  search(query: $query) { label value href type icon suggestions { label value href type icon } }
}`

	searchProductsDocument = `query SearchProducts($input: SearchProductsInput!) {
  searchProducts(input: $input) {
    totalFound searchId
    products { id title brand salesUnitSize icons priceV2 { now { amount } was { amount } discount { description promotionType } } availability { isOrderable } imagePack { small { url width height } } }
    facets { facets { label name type options { name value matches selected } } quickFilters { label name type options { name value matches selected } } }
  }
}`
)
