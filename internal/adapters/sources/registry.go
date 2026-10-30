package sources

import (
	"github.com/lucas-pelizzari/payment-investigation-engine/internal/adapters/sources/internalsource"
	"github.com/lucas-pelizzari/payment-investigation-engine/internal/adapters/sources/provider_a"
	"github.com/lucas-pelizzari/payment-investigation-engine/internal/adapters/sources/provider_b"
	"github.com/lucas-pelizzari/payment-investigation-engine/internal/domain/shared"
	"github.com/lucas-pelizzari/payment-investigation-engine/internal/domain/source"
	"github.com/lucas-pelizzari/payment-investigation-engine/internal/ports/persistence"
)

type Registry struct {
	adapters map[shared.SourceName]source.SourceAdapter
}

func NewRegistry(
	transferRepo persistence.TransferRepository,
	internalConfig internalsource.AdapterConfig,
	providerAConfig provider_a.AdapterConfig,
	providerBConfig provider_b.AdapterConfig,
) *Registry {
	adapters := make(map[shared.SourceName]source.SourceAdapter)

	if internalConfig.Enabled {
		adapters[shared.SourceInternal] = internalsource.NewAdapter(transferRepo, internalConfig)
	}
	if providerAConfig.Enabled {
		adapters[shared.SourceProviderA] = provider_a.NewAdapter(providerAConfig)
	}
	if providerBConfig.Enabled {
		adapters[shared.SourceProviderB] = provider_b.NewAdapter(providerBConfig)
	}

	return &Registry{adapters: adapters}
}

func (r *Registry) GetEnabledAdapters() []source.SourceAdapter {
	result := make([]source.SourceAdapter, 0, len(r.adapters))
	for _, a := range r.adapters {
		result = append(result, a)
	}
	return result
}

func (r *Registry) GetAdapter(name shared.SourceName) (source.SourceAdapter, bool) {
	a, ok := r.adapters[name]
	return a, ok
}

func (r *Registry) RegisterAdapter(adapter source.SourceAdapter) {
	r.adapters[adapter.Name()] = adapter
}
