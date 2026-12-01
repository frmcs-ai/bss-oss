// otlp.go — the OTLP/HTTP (JSON) ingest surface. It parses the subset of the
// OTLP trace payload the estate's impl/common/otel exporter emits (and that a
// real OpenTelemetry SDK / Collector also produces) into the flat internal
// Span model the store indexes. trace_id/span_id are hex strings (the
// interoperable OTLP/JSON convention); 64-bit times arrive string-encoded.
package obs

import "strconv"

// otlpTraces is the incoming OTLP/HTTP JSON body.
type otlpTraces struct {
	ResourceSpans []struct {
		Resource struct {
			Attributes []otlpKV `json:"attributes"`
		} `json:"resource"`
		ScopeSpans []struct {
			Spans []struct {
				TraceID           string   `json:"traceId"`
				SpanID            string   `json:"spanId"`
				ParentSpanID      string   `json:"parentSpanId"`
				Name              string   `json:"name"`
				Kind              int      `json:"kind"`
				StartTimeUnixNano string   `json:"startTimeUnixNano"`
				EndTimeUnixNano   string   `json:"endTimeUnixNano"`
				Attributes        []otlpKV `json:"attributes"`
				Status            struct {
					Code    int    `json:"code"`
					Message string `json:"message"`
				} `json:"status"`
			} `json:"spans"`
		} `json:"scopeSpans"`
	} `json:"resourceSpans"`
}

type otlpKV struct {
	Key   string `json:"key"`
	Value struct {
		StringValue string `json:"stringValue"`
		IntValue    string `json:"intValue"`
		BoolValue   bool   `json:"boolValue"`
	} `json:"value"`
}

func kvString(kv otlpKV) string {
	if kv.Value.StringValue != "" {
		return kv.Value.StringValue
	}
	if kv.Value.IntValue != "" {
		return kv.Value.IntValue
	}
	if kv.Value.BoolValue {
		return "true"
	}
	return ""
}

// flatten converts an OTLP payload into internal Spans. The service name comes
// from the resource's service.name attribute (per span batch).
func flatten(p otlpTraces) []*Span {
	var out []*Span
	for _, rs := range p.ResourceSpans {
		svc := "unknown"
		for _, kv := range rs.Resource.Attributes {
			if kv.Key == "service.name" {
				if v := kvString(kv); v != "" {
					svc = v
				}
			}
		}
		for _, ss := range rs.ScopeSpans {
			for _, s := range ss.Spans {
				attrs := map[string]string{}
				for _, kv := range s.Attributes {
					attrs[kv.Key] = kvString(kv)
				}
				out = append(out, &Span{
					TraceID:    s.TraceID,
					SpanID:     s.SpanID,
					ParentID:   s.ParentSpanID,
					Name:       s.Name,
					Service:    svc,
					Kind:       s.Kind,
					StartNano:  parseNano(s.StartTimeUnixNano),
					EndNano:    parseNano(s.EndTimeUnixNano),
					Attrs:      attrs,
					StatusCode: s.Status.Code,
					StatusMsg:  s.Status.Message,
				})
			}
		}
	}
	return out
}

func parseNano(s string) int64 {
	n, _ := strconv.ParseInt(s, 10, 64)
	return n
}
