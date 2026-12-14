package ipam

import (
	"bytes"
	"encoding/gob"
	"testing"

	"github.com/stretchr/testify/require"
)

func TestPrefixes_JSON(t *testing.T) {

	p1 := Prefix{
		Cidr:              "192.168.0.0/24",
		ParentCidr:        "192.168.0.0/20",
		isParent:          false,
		childPrefixes:     map[string]string{},
		childPrefixLength: 0,
		ips:               map[string]string{"192.168.0.1": "", "192.168.0.2": ""},
		version:           0,
	}

	p2 := Prefix{
		Cidr:              "172.17.0.0/24",
		ParentCidr:        "172.17.0.0/20",
		isParent:          false,
		childPrefixes:     map[string]string{},
		childPrefixLength: 0,
		ips:               map[string]string{"172.17.0.1": "", "172.17.0.2": ""},
		version:           0,
	}

	p1j, err := p1.toJSON()
	require.NoError(t, err)
	require.NotNil(t, p1j)
	p2j, err := p2.toJSON()
	require.NoError(t, err)
	require.NotNil(t, p1j)

	p1reverse, err := fromJSON(p1j)
	require.NoError(t, err)
	require.NotNil(t, p1reverse)
	require.Equal(t, p1, p1reverse)

	p2reverse, err := fromJSON(p2j)
	require.NoError(t, err)
	require.NotNil(t, p2reverse)
	require.Equal(t, p2, p2reverse)

	ps1 := Prefixes{p1, p2}

	ps1j, err := ps1.toJSON()
	require.NoError(t, err)
	require.NotNil(t, ps1j)

	ps1reverse, err := fromJSONs(ps1j)
	require.NoError(t, err)
	require.NotNil(t, ps1reverse)
	require.Equal(t, ps1, ps1reverse)

}

func TestPrefix_JSONLegacyMigration(t *testing.T) {
	legacy := `{"Cidr":"10.0.0.0/16","ParentCidr":"","Namespace":"root",
		"AvailableChildPrefixes":{"10.0.0.0/24":false,"10.0.1.0/24":true},
		"ChildPrefixLength":0,"IsParent":true,
		"IPs":{"10.0.0.0":true,"10.0.0.5":false,"10.0.255.255":true},"Version":3}`

	p, err := fromJSON([]byte(legacy))
	require.NoError(t, err)
	require.Equal(t, map[string]string{"10.0.0.0/24": ""}, p.childPrefixes)
	require.Equal(t, map[string]string{"10.0.0.0": "", "10.0.255.255": ""}, p.ips)
	require.Equal(t, int64(3), p.version)
	require.True(t, p.isParent)

	js, err := p.toJSON()
	require.NoError(t, err)
	require.NotContains(t, string(js), "AvailableChildPrefixes")
	require.Contains(t, string(js), `"ChildPrefixes":{"10.0.0.0/24":""}`)
	require.Contains(t, string(js), `"IPs":{"10.0.0.0":"","10.0.255.255":""}`)

	again, err := fromJSON(js)
	require.NoError(t, err)
	require.Equal(t, p, again)
}

func TestPrefix_GobLegacyMigration(t *testing.T) {
	w := new(bytes.Buffer)
	encoder := gob.NewEncoder(w)
	for _, v := range []any{
		map[string]bool{"10.0.0.0/24": false, "10.0.1.0/24": true},
		0,
		true,
		map[string]bool{"10.0.0.0": true, "10.0.0.5": false},
		int64(3),
		"10.0.0.0/16",
		"",
	} {
		require.NoError(t, encoder.Encode(v))
	}

	var p Prefix
	require.NoError(t, p.GobDecode(w.Bytes()))
	require.Equal(t, Prefix{
		Cidr:          "10.0.0.0/16",
		isParent:      true,
		childPrefixes: map[string]string{"10.0.0.0/24": ""},
		ips:           map[string]string{"10.0.0.0": ""},
		version:       3,
	}, p)
}
