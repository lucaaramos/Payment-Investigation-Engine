package investigation

import (
	"context"
	"errors"
	"time"

	"github.com/lucas-pelizzari/payment-investigation-engine/internal/domain/money"
	"github.com/lucas-pelizzari/payment-investigation-engine/internal/domain/shared"
)

var (
	ErrInvestigationNotFound = errors.New("investigation not found")
)

type ExecutionStatus string

const (
	ExecutionStatusInProgress ExecutionStatus = "EN_PROGRESS"
	ExecutionStatusCompleted  ExecutionStatus = "COMPLETED"
	ExecutionStatusFailed     ExecutionStatus = "FAILED"
	ExecutionStatusCancelled  ExecutionStatus = "CANCELLED"
)

func (s ExecutionStatus) IsValid() bool {
	switch s {
	case ExecutionStatusInProgress, ExecutionStatusCompleted, ExecutionStatusFailed, ExecutionStatusCancelled:
		return true
	default:
		return false
	}
}

type QueryStatus string

const (
	QueryStatusSuccess         QueryStatus = "SUCCESS"
	QueryStatusNotFound        QueryStatus = "NOT_FOUND"
	QueryStatusTimeout         QueryStatus = "TIMEOUT"
	QueryStatusCommError       QueryStatus = "COMM_ERROR"
	QueryStatusInvalidResponse QueryStatus = "INVALID_RESPONSE"
	QueryStatusFinPending      QueryStatus = "FIN_PENDING"
	QueryStatusFinRejected     QueryStatus = "FIN_REJECTED"
	QueryStatusIndeterminate   QueryStatus = "INDETERMINATE"
)

func (s QueryStatus) IsValid() bool {
	switch s {
	case QueryStatusSuccess, QueryStatusNotFound, QueryStatusTimeout, QueryStatusCommError,
		QueryStatusInvalidResponse, QueryStatusFinPending, QueryStatusFinRejected, QueryStatusIndeterminate:
		return true
	default:
		return false
	}
}

func (s QueryStatus) IsTechnicalError() bool {
	switch s {
	case QueryStatusTimeout, QueryStatusCommError, QueryStatusInvalidResponse:
		return true
	default:
		return false
	}
}

func (s QueryStatus) IsFinancialStatus() bool {
	switch s {
	case QueryStatusFinPending, QueryStatusFinRejected:
		return true
	default:
		return false
	}
}

type NormalizedStatus string

const (
	NormalizedStatusConfirmed NormalizedStatus = "CONFIRMED"
	NormalizedStatusPending   NormalizedStatus = "PENDING"
	NormalizedStatusRejected  NormalizedStatus = "REJECTED"
	NormalizedStatusReturned  NormalizedStatus = "RETURNED"
	NormalizedStatusCancelled NormalizedStatus = "CANCELLED"
	NormalizedStatusUnknown   NormalizedStatus = "UNKNOWN"
)

func (s NormalizedStatus) IsValid() bool {
	switch s {
	case NormalizedStatusConfirmed, NormalizedStatusPending, NormalizedStatusRejected,
		NormalizedStatusReturned, NormalizedStatusCancelled, NormalizedStatusUnknown:
		return true
	default:
		return false
	}
}

func (s ExecutionStatus) String() string  { return string(s) }
func (s QueryStatus) String() string      { return string(s) }
func (s NormalizedStatus) String() string { return string(s) }

type SourceResult struct {
	ID               shared.SourceResultID
	InvestigationID  shared.InvestigationID
	SourceName       shared.SourceName
	QueryStatus      QueryStatus
	NormalizedStatus *NormalizedStatus
	SourceReference  string
	ExternalID       string
	Amount           *money.Money
	Currency         *money.Currency
	EventAt          *time.Time
	QueriedAt        time.Time
	ErrorCode        *string
	ErrorMessageSafe string
	RawResponseHash  string
}

func (sr *SourceResult) HasFinancialStatus() bool {
	return sr.NormalizedStatus != nil
}

func (sr *SourceResult) IsSuccessful() bool {
	return sr.QueryStatus == QueryStatusSuccess
}

func (sr *SourceResult) IsTechnicalError() bool {
	return sr.QueryStatus.IsTechnicalError()
}

type Investigation struct {
	ID               shared.InvestigationID
	TransferID       shared.TransferID
	ExecutionStatus  ExecutionStatus
	DiagnosisCode    *DiagnosisCode
	DiagnosisSummary string
	RulesVersion     string
	StartedAt        time.Time
	CompletedAt      *time.Time
	SourcesQueried   []shared.SourceName
	Evidence         []Evidence
	Limitations      []Limitation
	CorrelationID    string
}

func NewInvestigation(transferID shared.TransferID, correlationID string, rulesVersion string) *Investigation {
	now := time.Now()
	return &Investigation{
		ID:              shared.NewInvestigationID(),
		TransferID:      transferID,
		ExecutionStatus: ExecutionStatusInProgress,
		RulesVersion:    rulesVersion,
		StartedAt:       now,
		CorrelationID:   correlationID,
		SourcesQueried:  make([]shared.SourceName, 0),
		Evidence:        make([]Evidence, 0),
		Limitations:     make([]Limitation, 0),
	}
}

func (i *Investigation) Complete(diagnosis DiagnosisCode, summary string, evidence []Evidence, limitations []Limitation) {
	now := time.Now()
	i.ExecutionStatus = ExecutionStatusCompleted
	i.DiagnosisCode = &diagnosis
	i.DiagnosisSummary = summary
	i.CompletedAt = &now
	i.Evidence = evidence
	i.Limitations = limitations
}

func (i *Investigation) Fail() {
	now := time.Now()
	i.ExecutionStatus = ExecutionStatusFailed
	i.CompletedAt = &now
}

func (i *Investigation) Cancel() {
	now := time.Now()
	i.ExecutionStatus = ExecutionStatusCancelled
	i.CompletedAt = &now
}

func (i *Investigation) AddSourceQueried(source shared.SourceName) {
	i.SourcesQueried = append(i.SourcesQueried, source)
}

func (i *Investigation) IsCompleted() bool {
	return i.ExecutionStatus == ExecutionStatusCompleted
}

func (i *Investigation) IsTerminal() bool {
	return i.ExecutionStatus == ExecutionStatusCompleted ||
		i.ExecutionStatus == ExecutionStatusFailed ||
		i.ExecutionStatus == ExecutionStatusCancelled
}

type Evidence struct {
	SourceName       shared.SourceName
	QueryStatus      QueryStatus
	NormalizedStatus *NormalizedStatus
	KeyFinding       string
}

type Limitation string

const (
	LimitationSourceTimeout        Limitation = "SOURCE_TIMEOUT"
	LimitationSourceUnavailable    Limitation = "SOURCE_UNAVAILABLE"
	LimitationAmbiguousCorrelation Limitation = "AMBIGUOUS_CORRELATION"
	LimitationPartialResults       Limitation = "PARTIAL_RESULTS"
	LimitationNoSourcesConfigured  Limitation = "NO_SOURCES_CONFIGURED"
)

type DiagnosisCode string

const (
	DiagnosisConfirmed    DiagnosisCode = "CONFIRMED"
	DiagnosisPending      DiagnosisCode = "PENDING"
	DiagnosisNotFound     DiagnosisCode = "NOT_FOUND"
	DiagnosisInconsistent DiagnosisCode = "INCONSISTENT"
	DiagnosisInconclusive DiagnosisCode = "INCONCLUSIVE"
	DiagnosisPartial      DiagnosisCode = "PARTIAL"
)

func (d DiagnosisCode) IsValid() bool {
	switch d {
	case DiagnosisConfirmed, DiagnosisPending, DiagnosisNotFound,
		DiagnosisInconsistent, DiagnosisInconclusive, DiagnosisPartial:
		return true
	default:
		return false
	}
}

func (d DiagnosisCode) String() string { return string(d) }

type EventType string

const (
	EventTypeStarted         EventType = "STARTED"
	EventTypeSourceQueried   EventType = "SOURCE_QUERIED"
	EventTypeSourceResponded EventType = "SOURCE_RESPONDED"
	EventTypeCorrelated      EventType = "CORRELATED"
	EventTypeDiagnosed       EventType = "DIAGNOSED"
	EventTypePersisted       EventType = "PERSISTED"
	EventTypeFailed          EventType = "FAILED"
	EventTypeCancelled       EventType = "CANCELLED"
)

type InvestigationEvent struct {
	ID              shared.EventID
	InvestigationID shared.InvestigationID
	EventType       EventType
	OccurredAt      time.Time
	Details         map[string]any
	CorrelationID   string
}

func NewInvestigationEvent(investigationID shared.InvestigationID, eventType EventType, correlationID string, details map[string]any) *InvestigationEvent {
	return &InvestigationEvent{
		ID:              shared.NewEventID(),
		InvestigationID: investigationID,
		EventType:       eventType,
		OccurredAt:      time.Now(),
		Details:         details,
		CorrelationID:   correlationID,
	}
}

type InvestigationRepository interface {
	Save(ctx context.Context, inv *Investigation) error
	SaveSourceResults(ctx context.Context, results []*SourceResult) error
	SaveEvents(ctx context.Context, events []*InvestigationEvent) error
	GetByID(ctx context.Context, id shared.InvestigationID) (*Investigation, error)
	GetByTransferID(ctx context.Context, transferID shared.TransferID) ([]*Investigation, error)
	GetSourceResults(ctx context.Context, investigationID shared.InvestigationID) ([]*SourceResult, error)
	GetEvents(ctx context.Context, investigationID shared.InvestigationID) ([]*InvestigationEvent, error)
}
