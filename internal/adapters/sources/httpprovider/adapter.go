package httpprovider

import (
	"context"
	"fmt"
	"net/http"
	"net/url"
	"time"

	"github.com/lucas-pelizzari/payment-investigation-engine/internal/adapters/sources/httpclient"
	"github.com/lucas-pelizzari/payment-investigation-engine/internal/domain/investigation"
	"github.com/lucas-pelizzari/payment-investigation-engine/internal/domain/shared"
	"github.com/lucas-pelizzari/payment-investigation-engine/internal/domain/source"
)

const (
	defaultTransfersPath = "/v1/transfers"
	defaultHealthPath    = "/health"
)

type Config struct {
	Name          shared.SourceName
	BaseURL       string
	Timeout       time.Duration
	MaxRetries    int
	RetryBackoff  time.Duration
	AuthType      httpclient.AuthType
	APIKey        string
	APIKeyHeader  string
	TransfersPath string
	HealthPath    string
	HTTPClient    *http.Client
}

type Adapter struct {
	name          shared.SourceName
	client        *httpclient.Client
	timeout       time.Duration
	maxRetries    int
	retryBackoff  time.Duration
	transfersPath string
	healthPath    string
}

func NewAdapter(cfg Config) *Adapter {
	transfersPath := cfg.TransfersPath
	if transfersPath == "" {
		transfersPath = defaultTransfersPath
	}
	healthPath := cfg.HealthPath
	if healthPath == "" {
		healthPath = defaultHealthPath
	}

	client := httpclient.New(httpclient.Config{
		BaseURL:      cfg.BaseURL,
		Timeout:      cfg.Timeout,
		MaxRetries:   cfg.MaxRetries,
		RetryBackoff: cfg.RetryBackoff,
		AuthType:     cfg.AuthType,
		APIKey:       cfg.APIKey,
		APIKeyHeader: cfg.APIKeyHeader,
		HTTPClient:   cfg.HTTPClient,
	})

	return &Adapter{
		name:          cfg.Name,
		client:        client,
		timeout:       cfg.Timeout,
		maxRetries:    cfg.MaxRetries,
		retryBackoff:  cfg.RetryBackoff,
		transfersPath: transfersPath,
		healthPath:    healthPath,
	}
}

func (a *Adapter) Name() shared.SourceName {
	return a.name
}

func (a *Adapter) Query(ctx context.Context, req source.QueryRequest) (source.SourceResult, error) {
	path, query := a.buildQueryTarget(req)

	resp, err := a.client.Get(ctx, path, query)
	if err != nil {
		return source.SourceResult{SourceName: a.name}, err
	}

	now := time.Now()

	if resp.StatusCode == http.StatusNotFound {
		code := "SOURCE_NOT_FOUND"
		return source.SourceResult{
			SourceName:       a.name,
			QueryStatus:      investigation.QueryStatusNotFound,
			ErrorCode:        &code,
			ErrorMessageSafe: fmt.Sprintf("transfer not found in %s", a.name),
			QueriedAt:        now.UTC().Format(time.RFC3339),
			RawResponseHash:  resp.RawHash,
		}, nil
	}

	if resp.StatusCode < http.StatusOK || resp.StatusCode >= http.StatusMultipleChoices {
		return source.SourceResult{SourceName: a.name}, httpclient.MapHTTPErrorStatus(resp.StatusCode, a.name.String())
	}

	res, err := mapBodyToSourceResult(a.name, resp.Body, resp.RawHash, now)
	if err != nil {
		return source.SourceResult{SourceName: a.name}, err
	}

	return res, nil
}

func (a *Adapter) HealthCheck(ctx context.Context) error {
	resp, err := a.client.Get(ctx, a.healthPath, nil)
	if err != nil {
		return err
	}
	if resp.StatusCode < http.StatusOK || resp.StatusCode >= http.StatusMultipleChoices {
		return httpclient.MapHTTPErrorStatus(resp.StatusCode, a.name.String())
	}
	return nil
}

func (a *Adapter) Config() source.AdapterConfig {
	return source.AdapterConfig{
		Timeout:      int(a.timeout.Milliseconds()),
		MaxRetries:   a.maxRetries,
		RetryBackoff: int(a.retryBackoff.Milliseconds()),
	}
}

func (a *Adapter) buildQueryTarget(req source.QueryRequest) (string, url.Values) {
	if extID := req.CorrelationIDs[a.name.String()+"_id"]; extID != "" {
		return a.transfersPath + "/" + url.PathEscape(extID), nil
	}

	ref := req.ExternalRef
	if knownRef := req.CorrelationIDs[a.name.String()]; knownRef != "" {
		ref = knownRef
	}

	query := url.Values{}
	if ref != "" {
		query.Set("external_ref", ref)
	}
	return a.transfersPath, query
}
