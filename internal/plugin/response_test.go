package plugin

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/argoproj/argo-rollouts/pkg/apis/rollouts/v1alpha1"
	log "github.com/sirupsen/logrus"
	"github.com/tj/assert"
)

// fakeOpensearch answers the info request made by newOpensearchAPI and
// replies to every search with the given status code and body.
func fakeOpensearch(t *testing.T, searchStatus int, searchBody string) *httptest.Server {
	t.Helper()
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		if r.URL.Path == "/" {
			_, _ = w.Write([]byte(`{"name":"fake","version":{"distribution":"opensearch","number":"2.11.0"}}`))
			return
		}
		w.WriteHeader(searchStatus)
		_, _ = w.Write([]byte(searchBody))
	}))
	t.Cleanup(server.Close)
	return server
}

func runAgainst(t *testing.T, address string) v1alpha1.Measurement {
	t.Helper()
	config, err := json.Marshal(map[string]interface{}{
		"address": address,
		"index":   "sample-index",
		"query":   `{"size":0}`,
	})
	assert.NoError(t, err)
	p := &RpcPlugin{LogCtx: *log.WithFields(log.Fields{"plugin-test": "opensearch"})}
	return p.Run(&v1alpha1.AnalysisRun{}, v1alpha1.Metric{
		Provider: v1alpha1.MetricProvider{
			Plugin: map[string]json.RawMessage{"argoproj-labs/opensearch-metric-plugin": config},
		},
		SuccessCondition: "result[len(result)-1] <= result[len(result)-2]",
	})
}

func TestRunResponses(t *testing.T) {
	tests := []struct {
		name         string
		status       int
		body         string
		phase        v1alpha1.AnalysisPhase
		value        string
		errorMessage string
	}{
		{
			name:   "buckets from logs_per_5min",
			status: http.StatusOK,
			body: `{"took":3,"hits":{"total":{"value":10,"relation":"eq"}},"aggregations":{"logs_per_5min":{"buckets":[
				{"key":1729864800000,"doc_count":523779,"error_logs":{"doc_count":0}},
				{"key":1729865100000,"doc_count":343716,"error_logs":{"doc_count":0}}]}}}`,
			phase: v1alpha1.AnalysisPhaseSuccessful,
			value: "[523779,343716]",
		},
		{
			name:         "no aggregations in the response",
			status:       http.StatusOK,
			body:         `{"took":3,"hits":{"total":{"value":10,"relation":"eq"},"hits":[]}}`,
			phase:        v1alpha1.AnalysisPhaseError,
			errorMessage: `response has no aggregation named "logs_per_5min"`,
		},
		{
			name:         "aggregation with another name",
			status:       http.StatusOK,
			body:         `{"took":3,"hits":{"total":{"value":10,"relation":"eq"}},"aggregations":{"errors_per_15min":{"buckets":[]}}}`,
			phase:        v1alpha1.AnalysisPhaseError,
			errorMessage: `response has no aggregation named "logs_per_5min"`,
		},
		{
			name:         "aggregation without buckets",
			status:       http.StatusOK,
			body:         `{"took":3,"hits":{"total":{"value":10,"relation":"eq"}},"aggregations":{"logs_per_5min":{"value":42}}}`,
			phase:        v1alpha1.AnalysisPhaseError,
			errorMessage: `aggregation "logs_per_5min" has no buckets`,
		},
		{
			name:   "response without hits and took",
			status: http.StatusOK,
			body:   `{"aggregations":{"logs_per_5min":{"buckets":[{"doc_count":3},{"doc_count":2}]}}}`,
			phase:  v1alpha1.AnalysisPhaseSuccessful,
			value:  "[3,2]",
		},
		{
			name:         "bucket that is not an object",
			status:       http.StatusOK,
			body:         `{"took":3,"hits":{"total":{"value":10,"relation":"eq"}},"aggregations":{"logs_per_5min":{"buckets":[3,2]}}}`,
			phase:        v1alpha1.AnalysisPhaseError,
			errorMessage: "doc_count is not of type float64",
		},
		{
			name:         "error response without an error object",
			status:       http.StatusBadRequest,
			body:         `{"error":"no handler found for uri [/sample-index/_search]","status":400}`,
			phase:        v1alpha1.AnalysisPhaseError,
			errorMessage: "[400 Bad Request] no handler found for uri [/sample-index/_search]",
		},
		{
			name:         "error response with an error object",
			status:       http.StatusNotFound,
			body:         `{"error":{"type":"index_not_found_exception","reason":"no such index [sample-index]"},"status":404}`,
			phase:        v1alpha1.AnalysisPhaseError,
			errorMessage: "[404 Not Found] index_not_found_exception: no such index [sample-index]",
		},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			server := fakeOpensearch(t, test.status, test.body)
			measurement := runAgainst(t, server.URL)
			assert.Equal(t, test.phase, measurement.Phase)
			assert.Equal(t, test.value, measurement.Value)
			assert.Equal(t, test.errorMessage, measurement.Message)
		})
	}
}
