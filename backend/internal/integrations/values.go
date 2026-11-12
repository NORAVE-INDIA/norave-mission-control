package integrations

import (
	"context"
	"errors"
	"fmt"

	"github.com/NORAVE-INDIA/norave-mission-control/backend/internal/platform/dbq"
	"github.com/NORAVE-INDIA/norave-mission-control/backend/internal/vault/crypto"
)

// Values reads the saved settings of an integration from the Vault, "" for one not saved. A nil master key
// (Vault not set up) reads nothing. Values never leave the server and are never logged.
func Values(ctx context.Context, d dbq.DBTX, master []byte, in Integration) (map[string]string, error) {
	out := map[string]string{}
	if len(master) == 0 {
		return out, nil
	}
	q := dbq.New(d)
	for _, f := range in.Fields {
		item, err := q.GetIntegrationItem(ctx, in.ItemKey(f))
		if isNoRows(err) {
			continue
		}
		if err != nil {
			return nil, fmt.Errorf("read %s %s: %w", in.Key, f.Key, err)
		}
		value, _, err := crypto.OpenItem(master, item.ID, item.Name, sealedOf(item))
		if err != nil {
			return nil, errors.Join(errUndecryptable, fmt.Errorf("open %s %s", in.Key, f.Key))
		}
		out[f.Key] = string(value)
	}
	return out, nil
}
