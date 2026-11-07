package sources

import (
	"github.com/lucas-pelizzari/payment-investigation-engine/internal/domain/shared"
	"github.com/lucas-pelizzari/payment-investigation-engine/internal/domain/source"
)

type SourceRegistry interface {
	GetEnabledAdapters() []source.SourceAdapter
	GetAdapter(name shared.SourceName) (source.SourceAdapter, bool)
	RegisterAdapter(adapter source.SourceAdapter)
}
