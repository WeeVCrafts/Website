// Package packaging plans physical cartons from measurements in millimetres and grams.
package packaging

import (
	"cmp"
	"encoding/json"
	"slices"
)

type Size struct{ L, W, H int }

func (s Size) Valid() bool {
	return s.L > 0 && s.W > 0 && s.H > 0 && max(s.L, s.W, s.H) <= 2000
}

func (s Size) fits(box Size) bool {
	return s.L <= box.L && s.W <= box.W && s.H <= box.H
}

func (s Size) volume() int64 { return int64(s.L) * int64(s.W) * int64(s.H) }

type Item struct {
	Pickup                                       string
	Variant                                      int64
	Quantity                                     int
	Product, Wrapped                             Size
	Weight, WrappedWeight, TopLoad               int
	PreparationDays                              int `json:",omitempty"`
	Separate, Fragile, FullRotation, TurnUpright bool
}

func (i Item) Valid() bool {
	return i.Variant > 0 && i.Product.Valid() && i.Wrapped.Valid() && i.Product.fits(i.Wrapped) &&
		i.Weight > 0 && i.WrappedWeight >= i.Weight && i.WrappedWeight <= 50000 &&
		i.TopLoad >= 0 && i.TopLoad <= 50000 && i.PreparationDays >= 0 && i.PreparationDays <= 14
}

type Carton struct {
	Pickup                 string
	ID                     int64
	Name                   string
	Inside, Outside        Size
	Tare, Filler, MaxGross int
	MaterialCents          int
	Available              *int
}

func (c Carton) Valid() bool {
	return c.Inside.Valid() && c.Outside.Valid() && c.Inside.fits(c.Outside) &&
		c.Tare > 0 && c.Tare <= 50000 && c.Filler >= 0 && c.Filler <= 50000 &&
		c.MaxGross > c.Tare+c.Filler && c.MaxGross <= 50000 && c.MaterialCents >= 0 && c.MaterialCents <= 10000000
}

type Parcel struct {
	CartonID      int64         `json:"carton_id"`
	CartonName    string        `json:"carton_name"`
	Outside       Size          `json:"outside_mm"`
	Weight        int           `json:"weight_grams"`
	Items         map[int64]int `json:"items"`
	MaterialCents int           `json:"material_cents,omitempty"`
	Placements    []Placement   `json:"placements,omitempty"`
}

type Placement struct {
	Variant int64 `json:"variant_id"`
	Offset  Size  `json:"offset_mm"`
	Size    Size  `json:"size_mm"`
}

// Plans compares bounded first-fit layouts and per-item cartons. A layout is
// included only if it places every unit, with clearance and gross limits
// already accounted for by the seller's inside dimensions and wrapped data.
func Plans(items []Item, cartons []Carton) [][]Parcel {
	if len(items) == 0 || len(cartons) == 0 || len(cartons) > 8 {
		return nil
	}
	var units []Item
	for _, item := range items {
		if !item.Valid() || item.Quantity < 1 || item.Quantity > 32-len(units) {
			return nil
		}
		for range item.Quantity {
			units = append(units, item)
		}
	}
	slices.SortStableFunc(units, func(a, b Item) int {
		return cmp.Or(cmp.Compare(b.Wrapped.volume(), a.Wrapped.volume()), cmp.Compare(b.WrappedWeight, a.WrappedWeight), cmp.Compare(a.Variant, b.Variant))
	})
	cartons = slices.Clone(cartons)
	slices.SortFunc(cartons, func(a, b Carton) int {
		return cmp.Or(cmp.Compare(a.Outside.volume(), b.Outside.volume()), cmp.Compare(a.ID, b.ID))
	})
	var plans [][]Parcel
	seen := make(map[string]bool)
	add := func(boxes []packedCarton) {
		if len(boxes) == 0 {
			return
		}
		plan := make([]Parcel, 0, len(boxes))
		for _, box := range boxes {
			p := Parcel{CartonID: box.ID, CartonName: box.Name, Outside: box.Outside, Weight: box.weight, Items: make(map[int64]int), MaterialCents: box.MaterialCents}
			for _, piece := range box.pieces {
				p.Items[piece.item.Variant]++
			}
			plan = append(plan, p)
		}
		encoded, _ := json.Marshal(plan)
		key := string(encoded)
		if !seen[key] {
			for i, box := range boxes {
				for _, piece := range box.pieces {
					plan[i].Placements = append(plan[i].Placements, Placement{piece.item.Variant, Size{piece.x, piece.y, piece.z}, piece.size})
				}
			}
			seen[key] = true
			plans = append(plans, plan)
		}
	}
	// Also try sturdy bases first. A large fragile piece placed first can
	// otherwise block an arrangement that is safe with a smaller base.
	bases := slices.Clone(units)
	slices.SortStableFunc(bases, func(a, b Item) int {
		if a.Fragile != b.Fragile {
			if a.Fragile {
				return 1
			}
			return -1
		}
		return cmp.Compare(b.TopLoad, a.TopLoad)
	})
	tryBases := !slices.Equal(units, bases)
	for i := range cartons {
		// Try each carton as first choice, then the remaining cartons in
		// ascending order. Mixed footprints may require different boxes.
		ordered := append([]Carton{cartons[i]}, cartons[:i]...)
		ordered = append(ordered, cartons[i+1:]...)
		add(pack(units, ordered, false))
		if tryBases {
			add(pack(bases, ordered, false))
		}
	}
	add(pack(units, cartons, true))
	return plans
}

type piece struct {
	item    Item
	x, y, z int
	size    Size
	support int
	load    int
}

type packedCarton struct {
	Carton
	weight int
	pieces []piece
}

func pack(units []Item, cartons []Carton, individual bool) []packedCarton {
	var boxes []packedCarton
	used := make(map[int64]int)
	for _, item := range units {
		placed := false
		if !individual {
			for i := range boxes {
				if boxes[i].add(item) {
					placed = true
					break
				}
			}
		}
		if placed {
			continue
		}
		for _, carton := range cartons {
			if carton.Available != nil && used[carton.ID] >= *carton.Available {
				continue
			}
			box := packedCarton{Carton: carton, weight: carton.Tare + carton.Filler}
			if carton.Valid() && box.add(item) {
				boxes = append(boxes, box)
				used[carton.ID]++
				placed = true
				break
			}
		}
		if !placed {
			return nil
		}
	}
	return boxes
}

func (b *packedCarton) add(item Item) bool {
	if b.weight+item.WrappedWeight > b.MaxGross ||
		(len(b.pieces) > 0 && (item.Separate || b.pieces[0].item.Separate)) {
		return false
	}
	xs, ys, zs := []int{0}, []int{0}, []int{0}
	for _, p := range b.pieces {
		xs = append(xs, p.x, p.x+p.size.L)
		ys = append(ys, p.y, p.y+p.size.W)
		zs = append(zs, p.z+p.size.H)
	}
	for _, edges := range [][]int{xs, ys, zs} {
		slices.Sort(edges)
	}
	xs, ys, zs = slices.Compact(xs), slices.Compact(ys), slices.Compact(zs)
	rotations := orientations(item)
	attempts := 0
	for _, z := range zs {
		for _, y := range ys {
			for _, x := range xs {
				for _, size := range rotations {
					attempts++
					if attempts > 6000 {
						return false
					}
					p := piece{item: item, x: x, y: y, z: z, size: size, support: -1}
					if !b.placeable(&p) {
						continue
					}
					for s := p.support; s >= 0; s = b.pieces[s].support {
						b.pieces[s].load += item.WrappedWeight
					}
					b.pieces = append(b.pieces, p)
					b.weight += item.WrappedWeight
					return true
				}
			}
		}
	}
	return false
}

func (b *packedCarton) placeable(p *piece) bool {
	if !(Size{p.x + p.size.L, p.y + p.size.W, p.z + p.size.H}).fits(b.Inside) {
		return false
	}
	for i, other := range b.pieces {
		if p.x < other.x+other.size.L && other.x < p.x+p.size.L &&
			p.y < other.y+other.size.W && other.y < p.y+p.size.W &&
			p.z < other.z+other.size.H && other.z < p.z+p.size.H {
			return false
		}
		if p.z == other.z+other.size.H && p.x >= other.x && p.y >= other.y &&
			p.x+p.size.L <= other.x+other.size.L && p.y+p.size.W <= other.y+other.size.W {
			p.support = i
		}
	}
	for s := p.support; s >= 0; s = b.pieces[s].support {
		support := b.pieces[s]
		if support.item.Fragile || support.load+p.item.WrappedWeight > support.item.TopLoad {
			return false
		}
	}
	return p.z == 0 || p.support >= 0
}

func orientations(i Item) []Size {
	x, y, z := i.Wrapped.L, i.Wrapped.W, i.Wrapped.H
	options := []Size{{x, y, z}}
	if i.TurnUpright || i.FullRotation {
		options = append(options, Size{y, x, z})
	}
	if i.FullRotation {
		options = append(options, Size{x, z, y}, Size{z, x, y}, Size{y, z, x}, Size{z, y, x})
	}
	return slices.Compact(options)
}
