package app

import (
	"fmt"
	"sync"

	"EthereumConnectorService/internal/domain/ports"
)

// Registry is a simple in-memory registry for pluggable providers (signers, ethereum providers, workers).
// Use this to register factories during app startup (FX provides) and resolve them later.
// This is intentionally small and thread-safe.
type Registry struct {
	mu      sync.RWMutex
	signers map[string]func() (ports.WalletSignerPort, error)
	// add other registries as needed (providers, workers)
}

func NewRegistry() *Registry {
	return &Registry{
		signers: make(map[string]func() (ports.WalletSignerPort, error)),
	}
}

func (r *Registry) RegisterSigner(name string, factory func() (ports.WalletSignerPort, error)) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.signers[name] = factory
}

func (r *Registry) GetSigner(name string) (ports.WalletSignerPort, error) {
	r.mu.RLock()
	f, ok := r.signers[name]
	r.mu.RUnlock()
	if !ok {
		return nil, ErrFactoryNotFound(name)
	}
	return f()
}

// ErrFactoryNotFound is returned when a requested factory is missing.
func ErrFactoryNotFound(name string) error {
	return fmt.Errorf("factory not found: %s", name)
}
