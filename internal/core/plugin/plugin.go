// Package plugin holds the registry behind the Register functions of protocol
// adapters and capabilities. Unlike an infrastructure driver, of which the
// configuration picks one, every registered plugin is built.
package plugin

import (
	"fmt"
	"maps"
	"slices"
	"sync"
)

// Named is what every plugin has.
type Named interface{ Name() string }

// Registry maps names to factories that build a T from an environment E. It is
// safe for concurrent use.
type Registry[E any, T Named] struct {
	kind string
	mu   sync.Mutex
	m    map[string]func(E) (T, error)
}

// NewRegistry returns an empty registry; kind ("protocol") prefixes messages.
func NewRegistry[E any, T Named](kind string) *Registry[E, T] {
	return &Registry[E, T]{kind: kind, m: map[string]func(E) (T, error){}}
}

// Register adds a plugin. It panics on an empty name, a nil factory or a
// duplicate, all of which are programming errors.
func (r *Registry[E, T]) Register(name string, f func(E) (T, error)) {
	r.mu.Lock()
	defer r.mu.Unlock()
	if name == "" || f == nil {
		panic(r.kind + ": Register needs a name and a factory")
	}
	if _, dup := r.m[name]; dup {
		panic(fmt.Sprintf("%s: %q registered twice", r.kind, name))
	}
	r.m[name] = f
}

// Len returns the number of registered plugins.
func (r *Registry[E, T]) Len() int {
	r.mu.Lock()
	defer r.mu.Unlock()
	return len(r.m)
}

// Names returns the names of the registered plugins, sorted.
func (r *Registry[E, T]) Names() []string {
	r.mu.Lock()
	defer r.mu.Unlock()
	return slices.Sorted(maps.Keys(r.m))
}

// Build builds every plugin, in the order of their names.
func (r *Registry[E, T]) Build(env func(name string) E) ([]T, error) {
	r.mu.Lock()
	factories := maps.Clone(r.m)
	r.mu.Unlock()
	var out []T
	for _, name := range slices.Sorted(maps.Keys(factories)) {
		v, err := factories[name](env(name))
		if err != nil {
			return nil, fmt.Errorf("%s %q: %w", r.kind, name, err)
		}
		if v.Name() != name {
			return nil, fmt.Errorf("%s %q calls itself %q", r.kind, name, v.Name())
		}
		out = append(out, v)
	}
	return out, nil
}
