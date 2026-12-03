package diagnosis

import (
	"testing"

	"github.com/lucas-pelizzari/payment-investigation-engine/internal/domain/investigation"
	"github.com/lucas-pelizzari/payment-investigation-engine/internal/domain/money"
	"github.com/lucas-pelizzari/payment-investigation-engine/internal/domain/shared"
)

func moneyPtr(v int64) *money.Money {
	m := money.Money(v)
	return &m
}

func currencyPtr(c money.Currency) *money.Currency {
	return &c
}

func statusPtr(s investigation.NormalizedStatus) *investigation.NormalizedStatus {
	return &s
}

func TestCorrelationEngine_CorrelateWithKnownRef(t *testing.T) {
	ce := NewCorrelationEngine()

	internal := &investigation.SourceResult{
		SourceName:       shared.SourceInternal,
		QueryStatus:      investigation.QueryStatusSuccess,
		NormalizedStatus: statusPtr(investigation.NormalizedStatusPending),
		SourceReference:  "EXT-001",
		Amount:           moneyPtr(150050),
		Currency:         currencyPtr(money.CurrencyARS),
	}

	t.Run("matches via known external reference and external ID", func(t *testing.T) {
		external := &investigation.SourceResult{
			SourceName:       shared.SourceProviderA,
			QueryStatus:      investigation.QueryStatusSuccess,
			NormalizedStatus: statusPtr(investigation.NormalizedStatusConfirmed),
			SourceReference:  "EXT-001_prov_a",
			ExternalID:       "prov_a_999",
			Amount:           moneyPtr(150050),
			Currency:         currencyPtr(money.CurrencyARS),
		}

		knownRefs := map[shared.SourceName]KnownReference{
			shared.SourceProviderA: {
				SourceRef:  "EXT-001_prov_a",
				ExternalID: "prov_a_999",
			},
		}

		corrs := ce.CorrelateAllWithKnownRefs(internal, []*investigation.SourceResult{external}, knownRefs)
		if len(corrs) != 1 {
			t.Fatalf("expected 1 correlation, got %d", len(corrs))
		}
		if corrs[0].Result != CorrelationReliable {
			t.Fatalf("expected %s, got %s", CorrelationReliable, corrs[0].Result)
		}
	})

	t.Run("detects amount mismatch when reference matches", func(t *testing.T) {
		external := &investigation.SourceResult{
			SourceName:       shared.SourceProviderA,
			QueryStatus:      investigation.QueryStatusSuccess,
			NormalizedStatus: statusPtr(investigation.NormalizedStatusConfirmed),
			SourceReference:  "EXT-001",
			Amount:           moneyPtr(200000),
			Currency:         currencyPtr(money.CurrencyARS),
		}

		corr := ce.Correlate(internal, external)
		if corr.Result != CorrelationAmountMismatch {
			t.Fatalf("expected %s, got %s", CorrelationAmountMismatch, corr.Result)
		}
	})

	t.Run("marks ambiguous when only amount and currency match", func(t *testing.T) {
		external := &investigation.SourceResult{
			SourceName:       shared.SourceProviderB,
			QueryStatus:      investigation.QueryStatusSuccess,
			NormalizedStatus: statusPtr(investigation.NormalizedStatusConfirmed),
			SourceReference:  "OTHER-REF",
			Amount:           moneyPtr(150050),
			Currency:         currencyPtr(money.CurrencyARS),
		}

		corr := ce.Correlate(internal, external)
		if corr.Result != CorrelationAmbiguous {
			t.Fatalf("expected %s, got %s", CorrelationAmbiguous, corr.Result)
		}
	})
}

func TestEngine_Diagnose(t *testing.T) {
	eng := NewEngine("v1.0.0")

	t.Run("contradictory confirmed and rejected returns INCONSISTENT", func(t *testing.T) {
		results := []*investigation.SourceResult{
			{
				SourceName:       shared.SourceInternal,
				QueryStatus:      investigation.QueryStatusSuccess,
				NormalizedStatus: statusPtr(investigation.NormalizedStatusPending),
			},
			{
				SourceName:       shared.SourceProviderA,
				QueryStatus:      investigation.QueryStatusSuccess,
				NormalizedStatus: statusPtr(investigation.NormalizedStatusConfirmed),
			},
			{
				SourceName:       shared.SourceProviderB,
				QueryStatus:      investigation.QueryStatusSuccess,
				NormalizedStatus: statusPtr(investigation.NormalizedStatusRejected),
			},
		}
		corrs := []Correlation{
			{SourceName: shared.SourceProviderA, Result: CorrelationReliable},
			{SourceName: shared.SourceProviderB, Result: CorrelationReliable},
		}

		diag := eng.Diagnose(results, corrs)
		if diag.Code != DiagnosisInconsistent {
			t.Fatalf("expected %s, got %s", DiagnosisInconsistent, diag.Code)
		}
	})

	t.Run("amount mismatch returns INCONSISTENT even if confirmed", func(t *testing.T) {
		results := []*investigation.SourceResult{
			{
				SourceName:       shared.SourceProviderA,
				QueryStatus:      investigation.QueryStatusSuccess,
				NormalizedStatus: statusPtr(investigation.NormalizedStatusConfirmed),
			},
		}
		corrs := []Correlation{
			{SourceName: shared.SourceProviderA, Result: CorrelationAmountMismatch},
		}

		diag := eng.Diagnose(results, corrs)
		if diag.Code != DiagnosisInconsistent {
			t.Fatalf("expected %s, got %s", DiagnosisInconsistent, diag.Code)
		}
	})

	t.Run("confirmed with reliable correlation returns CONFIRMED", func(t *testing.T) {
		results := []*investigation.SourceResult{
			{
				SourceName:       shared.SourceProviderA,
				QueryStatus:      investigation.QueryStatusSuccess,
				NormalizedStatus: statusPtr(investigation.NormalizedStatusConfirmed),
			},
		}
		corrs := []Correlation{
			{SourceName: shared.SourceProviderA, Result: CorrelationReliable},
		}

		diag := eng.Diagnose(results, corrs)
		if diag.Code != DiagnosisConfirmed {
			t.Fatalf("expected %s, got %s", DiagnosisConfirmed, diag.Code)
		}
	})

	t.Run("technical error with not found returns PARTIAL instead of NOT_FOUND", func(t *testing.T) {
		results := []*investigation.SourceResult{
			{
				SourceName:  shared.SourceProviderA,
				QueryStatus: investigation.QueryStatusNotFound,
			},
			{
				SourceName:  shared.SourceProviderB,
				QueryStatus: investigation.QueryStatusTimeout,
			},
		}

		diag := eng.Diagnose(results, nil)
		if diag.Code != DiagnosisPartial {
			t.Fatalf("expected %s, got %s", DiagnosisPartial, diag.Code)
		}
	})
}
