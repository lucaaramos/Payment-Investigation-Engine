package diagnosis

import (
	"github.com/lucas-pelizzari/payment-investigation-engine/internal/domain/investigation"
	"github.com/lucas-pelizzari/payment-investigation-engine/internal/domain/shared"
)

type DiagnosisCode = investigation.DiagnosisCode

type (
	Evidence   = investigation.Evidence
	Limitation = investigation.Limitation
)

const (
	DiagnosisConfirmed    DiagnosisCode = "CONFIRMED"
	DiagnosisPending      DiagnosisCode = "PENDING"
	DiagnosisNotFound     DiagnosisCode = "NOT_FOUND"
	DiagnosisInconsistent DiagnosisCode = "INCONSISTENT"
	DiagnosisInconclusive DiagnosisCode = "INCONCLUSIVE"
	DiagnosisPartial      DiagnosisCode = "PARTIAL"
)

type CorrelationResult string

const (
	CorrelationReliable         CorrelationResult = "RELIABLE"
	CorrelationAmbiguous        CorrelationResult = "AMBIGUOUS"
	CorrelationNotFound         CorrelationResult = "NOT_FOUND"
	CorrelationConflictingRefs  CorrelationResult = "CONFLICTING_REFS"
	CorrelationAmountMismatch   CorrelationResult = "AMOUNT_MISMATCH"
	CorrelationCurrencyMismatch CorrelationResult = "CURRENCY_MISMATCH"
)

type Correlation struct {
	SourceName       shared.SourceName
	Result           CorrelationResult
	InternalRef      string
	ExternalRef      string
	InternalAmount   int64
	ExternalAmount   int64
	InternalCurrency string
	ExternalCurrency string
	MatchedFields    []string
}

type Diagnosis struct {
	Code                DiagnosisCode
	Summary             string
	Evidence            []Evidence
	Limitations         []Limitation
	SourcesSupporting   []shared.SourceName
	SourcesNotResponded []shared.SourceName
	RulesVersion        string
}

const (
	LimitationSourceTimeout        Limitation = "SOURCE_TIMEOUT"
	LimitationSourceUnavailable    Limitation = "SOURCE_UNAVAILABLE"
	LimitationAmbiguousCorrelation Limitation = "AMBIGUOUS_CORRELATION"
	LimitationPartialResults       Limitation = "PARTIAL_RESULTS"
	LimitationNoSourcesConfigured  Limitation = "NO_SOURCES_CONFIGURED"
)

type Engine struct {
	rulesVersion string
}

func NewEngine(rulesVersion string) *Engine {
	return &Engine{rulesVersion: rulesVersion}
}

func (e *Engine) Diagnose(results []*investigation.SourceResult, correlations []Correlation) Diagnosis {
	evidence := e.buildEvidence(results)
	limitations := e.buildLimitations(results, correlations)

	hasTechnicalError := false
	hasFinancialConfirmed := false
	hasFinancialRejected := false
	hasFinancialPending := false
	allNotFound := true
	hasReliableCorrelation := false

	for _, r := range results {
		if r.IsTechnicalError() {
			hasTechnicalError = true
		}
		if r.HasFinancialStatus() {
			allNotFound = false
			switch *r.NormalizedStatus {
			case investigation.NormalizedStatusConfirmed:
				hasFinancialConfirmed = true
			case investigation.NormalizedStatusRejected:
				hasFinancialRejected = true
			case investigation.NormalizedStatusPending:
				hasFinancialPending = true
			}
		}
	}

	for _, c := range correlations {
		if c.Result == CorrelationReliable {
			hasReliableCorrelation = true
		}
	}

	var code DiagnosisCode
	var summary string
	supporting := make([]shared.SourceName, 0)
	notResponded := make([]shared.SourceName, 0)

	for _, r := range results {
		if r.IsSuccessful() || r.QueryStatus == investigation.QueryStatusFinPending || r.QueryStatus == investigation.QueryStatusFinRejected {
			supporting = append(supporting, r.SourceName)
		}
		if r.IsTechnicalError() {
			notResponded = append(notResponded, r.SourceName)
		}
	}

	if e.hasContradictoryFinancialStatus(results, correlations) {
		code = DiagnosisInconsistent
		summary = "Sources report contradictory financial statuses with reliable correlation"
	} else if e.hasCorrelationDiscrepancy(correlations) {
		code = DiagnosisInconsistent
		summary = "Sources report discrepant amount, currency, or references"
	} else if hasFinancialConfirmed && hasReliableCorrelation {
		code = DiagnosisConfirmed
		summary = "Transfer confirmed by at least one source with reliable correlation"
	} else if hasFinancialRejected && hasReliableCorrelation && !hasFinancialConfirmed {
		code = DiagnosisInconsistent
		summary = "Transfer rejected by source with reliable correlation; no confirmation found"
	} else if hasFinancialPending && !hasFinancialConfirmed && !hasFinancialRejected {
		code = DiagnosisPending
		summary = "Transfer pending according to sources; no confirmation or rejection found"
	} else if allNotFound && !hasTechnicalError {
		code = DiagnosisNotFound
		summary = "No source found the transfer"
	} else if hasTechnicalError {
		code = DiagnosisPartial
		summary = "Investigation incomplete due to source errors; partial results available"
	} else {
		code = DiagnosisInconclusive
		summary = "Insufficient evidence to reach a conclusion"
	}

	return Diagnosis{
		Code:                code,
		Summary:             summary,
		Evidence:            evidence,
		Limitations:         limitations,
		SourcesSupporting:   supporting,
		SourcesNotResponded: notResponded,
		RulesVersion:        e.rulesVersion,
	}
}

func (e *Engine) buildEvidence(results []*investigation.SourceResult) []Evidence {
	evidence := make([]Evidence, 0, len(results))
	for _, r := range results {
		keyFinding := e.keyFindingForResult(r)
		evidence = append(evidence, Evidence{
			SourceName:       r.SourceName,
			QueryStatus:      r.QueryStatus,
			NormalizedStatus: r.NormalizedStatus,
			KeyFinding:       keyFinding,
		})
	}
	return evidence
}

func (e *Engine) keyFindingForResult(r *investigation.SourceResult) string {
	switch r.QueryStatus {
	case investigation.QueryStatusSuccess:
		if r.NormalizedStatus != nil {
			return "Source reports " + string(*r.NormalizedStatus) + " for reference " + r.SourceReference
		}
		return "Source responded successfully but without financial status"
	case investigation.QueryStatusNotFound:
		return "Source did not find the transfer"
	case investigation.QueryStatusTimeout:
		return "Source query timed out"
	case investigation.QueryStatusCommError:
		return "Communication error with source"
	case investigation.QueryStatusInvalidResponse:
		return "Source returned invalid response"
	case investigation.QueryStatusFinPending:
		return "Source reports transfer as pending"
	case investigation.QueryStatusFinRejected:
		return "Source reports transfer as rejected"
	case investigation.QueryStatusIndeterminate:
		return "Source responded but status is indeterminate"
	default:
		return "Unknown query status"
	}
}

func (e *Engine) buildLimitations(results []*investigation.SourceResult, correlations []Correlation) []Limitation {
	limitations := make([]Limitation, 0)

	hasTimeout := false
	hasUnavailable := false
	hasAmbiguous := false

	for _, r := range results {
		switch r.QueryStatus {
		case investigation.QueryStatusTimeout:
			hasTimeout = true
		case investigation.QueryStatusCommError:
			hasUnavailable = true
		}
	}

	for _, c := range correlations {
		if c.Result == CorrelationAmbiguous {
			hasAmbiguous = true
		}
	}

	if hasTimeout {
		limitations = append(limitations, LimitationSourceTimeout)
	}
	if hasUnavailable {
		limitations = append(limitations, LimitationSourceUnavailable)
	}
	if hasAmbiguous {
		limitations = append(limitations, LimitationAmbiguousCorrelation)
	}
	if len(results) == 0 {
		limitations = append(limitations, LimitationNoSourcesConfigured)
	}

	return limitations
}

func (e *Engine) hasContradictoryFinancialStatus(results []*investigation.SourceResult, correlations []Correlation) bool {
	hasConfirmed := false
	hasRejected := false
	hasReliable := false

	for _, r := range results {
		if r.HasFinancialStatus() {
			switch *r.NormalizedStatus {
			case investigation.NormalizedStatusConfirmed:
				hasConfirmed = true
			case investigation.NormalizedStatusRejected:
				hasRejected = true
			}
		}
	}

	for _, c := range correlations {
		if c.Result == CorrelationReliable {
			hasReliable = true
		}
	}

	return hasReliable && hasConfirmed && hasRejected
}

func (e *Engine) hasCorrelationDiscrepancy(correlations []Correlation) bool {
	for _, c := range correlations {
		switch c.Result {
		case CorrelationAmountMismatch, CorrelationCurrencyMismatch, CorrelationConflictingRefs:
			return true
		}
	}
	return false
}
