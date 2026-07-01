package core

import "github.com/monetakit/monetakit/planfile"

// BindProviderIDs pins resolved provider price ids into the IR so the compiled
// planfile.lock.json records them (like a package-lock). ids maps a logical price
// key to its PSP id (created this apply, or already-managed). Runtime SDKs read
// these to resolve a slug -> price id without a live API call.
func BindProviderIDs(ir planfile.IR, provider string, ids map[string]string) {
	for _, p := range ir.Products {
		for _, lp := range p.Prices {
			id, ok := ids[lp.Key]
			if !ok || id == "" {
				continue
			}
			for vi := range lp.Versions {
				b, ok := lp.Versions[vi].ProviderIDs[provider]
				if !ok {
					continue
				}
				pid := id
				b.Status = "created"
				b.ID = &pid
				lp.Versions[vi].ProviderIDs[provider] = b // ProviderIDs is a shared map
			}
		}
	}
}
