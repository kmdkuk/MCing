package config

import (
	"crypto/sha256"
	"encoding/hex"
	"maps"
	"slices"
	"strconv"
)

// HashConfigData returns a digest of the files in the ConfigMap mcing-<name>.
// The controller hashes the data it generates and mcing-init hashes the files it reads at Pod start,
// so both sides must use this function. The result does not depend on the order of the keys.
func HashConfigData(data map[string]string) string {
	h := sha256.New()
	for _, k := range slices.Sorted(maps.Keys(data)) {
		v := data[k]
		// Prefix each field with its length, so that different maps never produce the same input.
		_, _ = h.Write([]byte(strconv.Itoa(len(k)) + ":" + k + strconv.Itoa(len(v)) + ":" + v))
	}
	return "sha256:" + hex.EncodeToString(h.Sum(nil))
}
