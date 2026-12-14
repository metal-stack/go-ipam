package ipam

import (
	"encoding/json"
	"fmt"
)

type prefixJSON struct {
	Prefix
	Namespace string `json:"Namespace"`
	// ChildPrefixes are the acquired child prefixes of this prefix with their allocation id
	ChildPrefixes map[string]string `json:"ChildPrefixes"`
	// AvailableChildPrefixes is the legacy representation of the child prefixes, only read to migrate existing prefixes.
	// true marks an available, false an acquired child prefix.
	AvailableChildPrefixes map[string]bool `json:"AvailableChildPrefixes,omitempty"`
	// TODO remove this in the next release
	ChildPrefixLength int     `json:"ChildPrefixLength"` // the length of the child prefixes. Legacy to migrate existing prefixes stored in the db to set the IsParent on reads.
	IsParent          bool    `json:"IsParent"`          // set to true if there are child prefixes
	IPs               ipsJSON `json:"IPs"`               // The acquired ips of this prefix with their allocation id
	Version           int64   `json:"Version"`           // Version is used for optimistic locking
}

// ipsJSON is written as map of ip to allocation id.
// For migration of existing prefixes it also reads the legacy map of ip to bool,
// where true ips are converted to an empty allocation id and false ips are dropped.
type ipsJSON map[string]string

func (m *ipsJSON) UnmarshalJSON(b []byte) error {
	var ips map[string]string
	err := json.Unmarshal(b, &ips)
	if err == nil {
		*m = ips
		return nil
	}
	var legacy map[string]bool
	if legacyErr := json.Unmarshal(b, &legacy); legacyErr != nil {
		return err
	}
	*m = migrateLegacyFlags(legacy, true)
	return nil
}

func (p prefixJSON) toPrefix() Prefix {
	// Legacy support only on reading from database, convert to isParent.
	// TODO remove this in the next release
	if p.ChildPrefixLength > 0 {
		p.IsParent = true
	}
	childPrefixes := p.ChildPrefixes
	if childPrefixes == nil {
		childPrefixes = migrateLegacyFlags(p.AvailableChildPrefixes, false)
	}
	ips := p.IPs
	if ips == nil {
		ips = make(map[string]string)
	}
	return Prefix{
		Cidr:              p.Cidr,
		ParentCidr:        p.ParentCidr,
		AllocationUUID:    p.AllocationUUID,
		childPrefixes:     childPrefixes,
		childPrefixLength: p.ChildPrefixLength,
		isParent:          p.IsParent,
		ips:               ips,
		version:           p.Version,
	}
}

func (p *Prefix) toPrefixJSON() prefixJSON {
	return prefixJSON{
		Prefix: Prefix{
			Cidr:           p.Cidr,
			ParentCidr:     p.ParentCidr,
			AllocationUUID: p.AllocationUUID,
		},
		ChildPrefixes: p.childPrefixes,
		IsParent:      p.isParent,
		// TODO remove this in the next release
		ChildPrefixLength: p.childPrefixLength,
		IPs:               p.ips,
		Version:           p.version,
	}
}

func (p *Prefix) toJSON() ([]byte, error) {
	pj, err := json.Marshal(p.toPrefixJSON()) // nolint:musttag
	if err != nil {
		return nil, fmt.Errorf("unable to marshal prefix:%w", err)
	}
	return pj, nil
}

func (ps Prefixes) toJSON() ([]byte, error) {
	var pfxjs []prefixJSON
	for _, p := range ps {
		pfxjs = append(pfxjs, p.toPrefixJSON())
	}
	pj, err := json.Marshal(pfxjs)
	if err != nil {
		return nil, fmt.Errorf("unable to marshal prefixes:%w", err)
	}
	return pj, nil
}

func fromJSON(js []byte) (Prefix, error) {
	var pre prefixJSON
	err := json.Unmarshal(js, &pre) // nolint:musttag
	if err != nil {
		return Prefix{}, fmt.Errorf("unable to unmarshal prefix:%w", err)
	}
	return pre.toPrefix(), nil
}

func fromJSONs(js []byte) (Prefixes, error) {
	var pres []prefixJSON
	err := json.Unmarshal(js, &pres)
	if err != nil {
		return Prefixes{}, fmt.Errorf("unable to unmarshal prefixes:%w", err)
	}
	var pfxs Prefixes
	for _, pj := range pres {
		pfxs = append(pfxs, pj.toPrefix())
	}
	return pfxs, nil
}
