package outbox

import "slices"

// Tags are what the store clears when an event arrives. This file is the one table that makes them.

// ProductTags lists the product by id and slug (and the old slug when it changed), the products list, and every
// collection that holds it. A product in too many collections uses the general collections tag instead.
func ProductTags(id, slug string, oldSlugs, collectionIDs []string) []string {
	tags := []string{"product:" + id, "product:" + slug}
	for _, o := range oldSlugs {
		if o != "" && o != slug {
			tags = append(tags, "product:"+o)
		}
	}
	tags = append(tags, "products")
	if len(tags)+len(collectionIDs) > MaxTags {
		return append(tags, "collections")
	}
	for _, c := range collectionIDs {
		tags = append(tags, "collection:"+c)
	}
	return unique(tags)
}

// CollectionTags lists the collection by id and slug (and the old slug), and the collections list.
func CollectionTags(id, slug string, oldSlugs []string) []string {
	tags := []string{"collection:" + id, "collection:" + slug}
	for _, o := range oldSlugs {
		if o != "" && o != slug {
			tags = append(tags, "collection:"+o)
		}
	}
	return unique(append(tags, "collections"))
}

// PriceTags lists what a price change clears: the product and the products list.
func PriceTags(productID string) []string { return []string{"product:" + productID, "products"} }

// TrendingTags lists the trending rail on the home page.
func TrendingTags() []string { return []string{"trending"} }

// LooksTags lists the looks (the runway and the lookbook sections) and the page of every product tagged in
// them, by id and slug. A look with more products than fit sends only the general tags.
func LooksTags(products map[string]string) []string {
	tags := []string{"looks", "products"}
	if 2+2*len(products) > MaxTags {
		return tags
	}
	for id, slug := range products {
		tags = append(tags, "product:"+id, "product:"+slug)
	}
	return unique(tags)
}

// SiteTags lists the site document.
func SiteTags() []string { return []string{"site"} }

func unique(in []string) []string {
	out := make([]string, 0, len(in))
	for _, t := range in {
		if !slices.Contains(out, t) {
			out = append(out, t)
		}
	}
	return out
}
