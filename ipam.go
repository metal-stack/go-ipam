package ipam

import (
	"context"
	"encoding/base64"
	"fmt"
	"sync"
	"uuid"
)

type namespaceContextKey struct{}

const (
	defaultNamespace = "root"
)

// Ipamer can be used to do IPAM stuff.
type Ipamer interface {
	// NewPrefix creates a new Prefix from a string notation.
	// This operation is scoped to the root namespace unless a different namespace is provided in the context.
	NewPrefix(ctx context.Context, cidr string, opts ...Option) (*Prefix, error)
	// DeletePrefix delete a Prefix from a string notation.
	// If the Prefix is not found an NotFoundError is returned.
	// This operation is scoped to the root namespace unless a different namespace is provided in the context.
	DeletePrefix(ctx context.Context, cidr string, opts ...Option) (*Prefix, error)
	// AcquireChildPrefix will return a Prefix with a smaller length from the given Prefix.
	// This operation is scoped to the root namespace unless a different namespace is provided in the context.
	AcquireChildPrefix(ctx context.Context, parentCidr string, length uint8, opts ...Option) (*Prefix, error)
	// AcquireSpecificChildPrefix will return a Prefix with a smaller length from the given Prefix.
	// This operation is scoped to the root namespace unless a different namespace is provided in the context.
	AcquireSpecificChildPrefix(ctx context.Context, parentCidr, childCidr string, opts ...Option) (*Prefix, error)
	// ReleaseChildPrefix will mark this child Prefix as available again.
	// This operation is scoped to the root namespace unless a different namespace is provided in the context.
	ReleaseChildPrefix(ctx context.Context, child *Prefix, opts ...Option) error
	// PrefixFrom will return a known Prefix.
	// This operation is scoped to the root namespace unless a different namespace is provided in the context.
	// If the IP is not found an NotFoundError is returned, otherwise the underlying error
	PrefixFrom(ctx context.Context, cidr string) (*Prefix, error)
	// AcquireSpecificIP will acquire given IP and mark this IP as used, if already in use, return nil.
	// If specificIP is empty, the next free IP is returned.
	// If there is no free IP an NoIPAvailableError is returned.
	// This operation is scoped to the root namespace unless a different namespace is provided in the context.
	AcquireSpecificIP(ctx context.Context, prefixCidr, specificIP string, opts ...Option) (*IP, error)
	// AcquireIP will return the next unused IP from this Prefix.
	// This operation is scoped to the root namespace unless a different namespace is provided in the context.
	AcquireIP(ctx context.Context, prefixCidr string, opts ...Option) (*IP, error)
	// ReleaseIP will release the given IP for later usage and returns the updated Prefix.
	// If the IP is not found an NotFoundError is returned.
	// This operation is scoped to the root namespace unless a different namespace is provided in the context.
	ReleaseIP(ctx context.Context, ip *IP, opts ...Option) (*Prefix, error)
	// ListIPs lists all allocated IPs of the given prefix
	ListIPs(ctx context.Context, prefixCidr string) ([]*IP, error)
	// ReleaseIPFromPrefix will release the given IP for later usage.
	// If the Prefix or the IP is not found an NotFoundError is returned.
	// This operation is scoped to the root namespace unless a different namespace is provided in the context.
	ReleaseIPFromPrefix(ctx context.Context, prefixCidr, ip string, opts ...Option) error
	// Dump all stored prefixes as json formatted string
	// This operation is scoped to the root namespace unless a different namespace is provided in the context.
	Dump(ctx context.Context) (string, error)
	// Load a previously created json formatted dump, deletes all prefixes before loading.
	// This operation is scoped to the root namespace unless a different namespace is provided in the context.
	Load(ctx context.Context, dump string) error
	// ReadAllPrefixCidrs retrieves all existing Prefix CIDRs from the underlying storage.
	// This operation is scoped to the root namespace unless a different namespace is provided in the context.
	ReadAllPrefixCidrs(ctx context.Context) ([]string, error)
	// CreateNamespace creates a namespace with the given name.
	// Any namespace provided in the context is ignored for this operation.
	// It is idempotent, so attempts to create a namespace which already exists will not return an error.
	CreateNamespace(ctx context.Context, namespace string) error
	// ListNamespaces returns a list of all namespaces.
	// Any namespace provided in the context is ignored for this operation.
	ListNamespaces(ctx context.Context) ([]string, error)
	// DeleteNamespaces deletes the namespace with the given name.
	// Any namespace provided in the context is ignored for this operation.
	// It not idempotent, so attempts to delete a namespace which does not exist will return an error.
	DeleteNamespace(ctx context.Context, namespace string) error
}

type ipamer struct {
	mu      sync.Mutex
	storage Storage
}

// New returns a Ipamer with in memory storage for networks, prefixes and ips.
func New(ctx context.Context) Ipamer {
	storage := NewMemory(ctx)
	return &ipamer{storage: storage}
}

// NewWithStorage allows you to create a Ipamer instance with your Storage implementation.
// The Storage interface must be implemented.
func NewWithStorage(storage Storage) Ipamer {
	return &ipamer{storage: storage}
}

type Option func(*allocationOptions)

type allocationOptions struct {
	allocationUUID string // canonical string form of the allocation uuid
	allocationID   string // compact form of the allocation uuid, as stored in the prefix
}

// WithAllocationUUID attaches an id to the allocation. Acquiring again with the
// same id from the same prefix returns the existing allocation, releasing with
// the id fails if the allocation is held by a different id.
func WithAllocationUUID(uuid string) Option {
	return func(o *allocationOptions) {
		o.allocationUUID = uuid
	}
}

func applyOptions(opts []Option) (allocationOptions, error) {
	var o allocationOptions
	for _, opt := range opts {
		opt(&o)
	}
	if o.allocationUUID != "" {
		u, err := uuid.Parse(o.allocationUUID)
		if err != nil {
			return o, fmt.Errorf("invalid allocation uuid %q: %w", o.allocationUUID, err)
		}
		o.allocationUUID = u.String()
		o.allocationID = allocationIDFromUUID(u)
	}
	return o, nil
}

// allocationIDFromUUID returns the compact form of u which is stored as value of
// the acquired ips and child prefixes of a prefix: the 16 bytes of the uuid
// encoded as unpadded base64url, 22 characters instead of the 36 of the canonical form.
func allocationIDFromUUID(u uuid.UUID) string {
	return base64.RawURLEncoding.EncodeToString(u[:])
}

// allocationUUIDFromID returns the canonical uuid string of a stored allocation id,
// empty if the allocation was made without an id.
func allocationUUIDFromID(id string) string {
	var u uuid.UUID
	if base64.RawURLEncoding.DecodedLen(len(id)) != len(u) {
		return ""
	}
	if n, err := base64.RawURLEncoding.Decode(u[:], []byte(id)); err != nil || n != len(u) {
		return ""
	}
	return u.String()
}

func NewContextWithNamespace(ctx context.Context, namespace string) context.Context {
	return context.WithValue(ctx, namespaceContextKey{}, namespace)
}
