package handler

import (
	"encoding/json"
	"math"
	"net/http"
	"sort"
	"strconv"
	"sync"

	"github.com/claude-code/observability/internal/ingestion"
)

type points struct {
	Temporality int `json:"aggregationTemporality"`
	Values      []struct {
		Attributes []ingestion.OTLPAttribute `json:"attributes"`
		Timestamp  json.Number               `json:"timeUnixNano"`
		Integer    json.Number               `json:"asInt"`
		Double     *float64                  `json:"asDouble"`
	} `json:"dataPoints"`
}
type metricsPayload struct {
	Resources []struct {
		Resource ingestion.OTLPResource `json:"resource"`
		Scopes   []struct {
			Metrics []struct {
				Name  string  `json:"name"`
				Sum   *points `json:"sum"`
				Gauge *points `json:"gauge"`
			} `json:"metrics"`
		} `json:"scopeMetrics"`
	} `json:"resourceMetrics"`
}
type sample struct {
	Name      string  `json:"name"`
	Session   string  `json:"sessionId"`
	Model     string  `json:"model"`
	Kind      string  `json:"type"`
	Value     float64 `json:"value"`
	timestamp int64
}
type metricBuffer struct {
	sync.Mutex
	series map[string]sample
}

func (b *metricBuffer) reset() { b.Lock(); defer b.Unlock(); b.series = nil }

// Keep exporter measurements separate from trace usage. A single generation
// can be reported by both channels. Never add them to the same bill.
func (b *metricBuffer) record(p metricsPayload) int {
	b.Lock()
	defer b.Unlock()
	if b.series == nil {
		b.series = make(map[string]sample)
	}
	rejected := 0
	for _, r := range p.Resources {
		for _, scope := range r.Scopes {
			for _, metric := range scope.Metrics {
				series := metric.Sum
				if series == nil {
					series = metric.Gauge
				}
				if series == nil {
					rejected++
					continue
				}
				for _, point := range series.Values {
					var value float64
					if point.Double != nil {
						value = *point.Double
					} else {
						n, err := point.Integer.Float64()
						if err != nil || math.IsInf(n, 0) {
							rejected++
							continue
						}
						value = n
					}
					ts, _ := strconv.ParseInt(point.Timestamp.String(), 10, 64)
					attrs := map[string]string{}
					for _, a := range r.Resource.Attributes {
						attrs[a.Key] = a.Value.StringValue
					}
					for _, a := range point.Attributes {
						attrs[a.Key] = a.Value.StringValue
					}
					s := sample{metric.Name, attrs["session.id"], attrs["model"], attrs["type"], value, ts}
					if len(s.Name) == 0 || len(s.Name)+len(s.Model)+len(s.Kind)+len(s.Session) > 512 {
						rejected++
						continue
					}
					key := s.Name + "\x00" + s.Session + "\x00" + s.Model + "\x00" + s.Kind
					old, ok := b.series[key]
					if !ok && len(b.series) >= 1024 {
						var first string
						earliest := int64(math.MaxInt64)
						for k, v := range b.series {
							if v.timestamp <= earliest {
								first = k
								earliest = v.timestamp
							}
						}
						delete(b.series, first)
					}
					if ok && ts > 0 && ts <= old.timestamp {
						continue
					}
					if series.Temporality == 1 {
						s.Value += old.Value
					}
					b.series[key] = s
				}
			}
		}
	}
	return rejected
}
func (h *IngestHandler) IngestOTLPMetrics(w http.ResponseWriter, r *http.Request) {
	var p metricsPayload
	if err := ReadJSON(r, &p); err != nil {
		WriteError(w, 400, "invalid OTLP metrics")
		return
	}
	rejected := h.metrics.record(p)
	h.traceService.NotifyMetrics()
	partial := map[string]any{}
	if rejected > 0 {
		partial["rejectedDataPoints"] = strconv.Itoa(rejected)
		partial["errorMessage"] = "Only numeric sum and gauge data points are supported"
	}
	WriteJSON(w, 200, map[string]any{"partialSuccess": partial})
}
func (h *IngestHandler) ListMeasurements(w http.ResponseWriter, r *http.Request) {
	h.metrics.Lock()
	list := make([]sample, 0, len(h.metrics.series))
	for _, pt := range h.metrics.series {
		list = append(list, pt)
	}
	h.metrics.Unlock()
	sort.Slice(list, func(i, j int) bool { return list[i].Name < list[j].Name })
	WriteSuccess(w, 200, list, len(list))
}
