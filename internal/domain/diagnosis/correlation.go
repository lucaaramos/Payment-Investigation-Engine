package diagnosis

import (
	"github.com/lucas-pelizzari/payment-investigation-engine/internal/domain/investigation"
	"github.com/lucas-pelizzari/payment-investigation-engine/internal/domain/shared"
)

type KnownReference struct {
	SourceRef  string
	ExternalID string
}

type CorrelationEngine struct{}

func NewCorrelationEngine() *CorrelationEngine {
	return &CorrelationEngine{}
}

func (e *CorrelationEngine) Correlate(internal *investigation.SourceResult, external *investigation.SourceResult) Correlation {
	return e.CorrelateWithKnownRef(internal, external, nil)
}

func (e *CorrelationEngine) CorrelateWithKnownRef(
	internal *investigation.SourceResult,
	external *investigation.SourceResult,
	knownRef *KnownReference,
) Correlation {
	if external.QueryStatus == investigation.QueryStatusNotFound {
		return Correlation{
			SourceName:  external.SourceName,
			Result:      CorrelationNotFound,
			InternalRef: internal.SourceReference,
			ExternalRef: "",
		}
	}

	if external.QueryStatus.IsTechnicalError() {
		return Correlation{
			SourceName:  external.SourceName,
			Result:      CorrelationNotFound,
			InternalRef: internal.SourceReference,
			ExternalRef: external.SourceReference,
		}
	}

	matchedFields := make([]string, 0)

	refMatch := external.SourceReference != "" && (internal.SourceReference == external.SourceReference ||
		(knownRef != nil && knownRef.SourceRef != "" && knownRef.SourceRef == external.SourceReference))
	if refMatch {
		matchedFields = append(matchedFields, "source_reference")
	}

	extIDMatch := external.ExternalID != "" && ((internal.ExternalID != "" && internal.ExternalID == external.ExternalID) ||
		(knownRef != nil && knownRef.ExternalID != "" && knownRef.ExternalID == external.ExternalID))
	if extIDMatch {
		matchedFields = append(matchedFields, "external_id")
	}

	amountMatch := internal.Amount != nil && external.Amount != nil && internal.Amount.Cmp(*external.Amount) == 0
	if amountMatch {
		matchedFields = append(matchedFields, "amount")
	}

	currencyMatch := internal.Currency != nil && external.Currency != nil && *internal.Currency == *external.Currency
	if currencyMatch {
		matchedFields = append(matchedFields, "currency")
	}

	var result CorrelationResult
	var internalRef, externalRef string
	var internalAmt, externalAmt int64
	var internalCurr, externalCurr string

	if internal.Amount != nil {
		internalAmt = internal.Amount.Int64()
	}
	if external.Amount != nil {
		externalAmt = external.Amount.Int64()
	}
	if internal.Currency != nil {
		internalCurr = internal.Currency.String()
	}
	if external.Currency != nil {
		externalCurr = external.Currency.String()
	}
	internalRef = internal.SourceReference
	externalRef = external.SourceReference

	if refMatch || extIDMatch {
		if amountMatch && currencyMatch {
			result = CorrelationReliable
		} else if !amountMatch && !currencyMatch {
			result = CorrelationConflictingRefs
		} else if !amountMatch {
			result = CorrelationAmountMismatch
		} else if !currencyMatch {
			result = CorrelationCurrencyMismatch
		} else {
			result = CorrelationReliable
		}
	} else if amountMatch && currencyMatch {
		result = CorrelationAmbiguous
	} else {
		result = CorrelationNotFound
	}

	return Correlation{
		SourceName:       external.SourceName,
		Result:           result,
		InternalRef:      internalRef,
		ExternalRef:      externalRef,
		InternalAmount:   internalAmt,
		ExternalAmount:   externalAmt,
		InternalCurrency: internalCurr,
		ExternalCurrency: externalCurr,
		MatchedFields:    matchedFields,
	}
}

func (e *CorrelationEngine) CorrelateAll(internal *investigation.SourceResult, externals []*investigation.SourceResult) []Correlation {
	return e.CorrelateAllWithKnownRefs(internal, externals, nil)
}

func (e *CorrelationEngine) CorrelateAllWithKnownRefs(
	internal *investigation.SourceResult,
	externals []*investigation.SourceResult,
	knownRefs map[shared.SourceName]KnownReference,
) []Correlation {
	correlations := make([]Correlation, 0, len(externals))
	for _, ext := range externals {
		var known *KnownReference
		if knownRefs != nil {
			if ref, ok := knownRefs[ext.SourceName]; ok {
				refCopy := ref
				known = &refCopy
			}
		}
		correlations = append(correlations, e.CorrelateWithKnownRef(internal, ext, known))
	}
	return correlations
}
