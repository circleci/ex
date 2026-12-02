package fakestatsd

import (
	"bytes"
	"net"
	"slices"
	"strings"
	"sync"

	"gotest.tools/v3/assert"

	"github.com/circleci/ex/testing/internal/types"
)

type FakeStatsd struct {
	connection *net.UDPConn

	// mutable state
	mu      sync.RWMutex
	metrics []Metric
}

func New(t types.TestingTB) *FakeStatsd {
	t.Helper()

	addr, err := net.ResolveUDPAddr("udp", "localhost:0")
	assert.Assert(t, err)

	conn, err := net.ListenUDP("udp", addr)
	assert.Assert(t, err)

	s := &FakeStatsd{
		connection: conn,
	}
	go s.listen()
	t.Cleanup(s.close)

	return s
}

func (s *FakeStatsd) Addr() string {
	return s.connection.LocalAddr().String()
}

type Metric struct {
	Name  string
	Type  string
	Value string
	Tags  []string
}

func (s *FakeStatsd) Metrics() []Metric {
	s.mu.RLock()
	defer s.mu.RUnlock()

	metrics := make([]Metric, len(s.metrics))
	copy(metrics, s.metrics)
	return metrics
}

func (s *FakeStatsd) Reset() {
	s.mu.Lock()
	defer s.mu.Unlock()

	s.metrics = nil
}

func (s *FakeStatsd) recordMetric(m Metric) {
	s.mu.Lock()
	defer s.mu.Unlock()

	s.metrics = append(s.metrics, m)
}

func (s *FakeStatsd) listen() {
	buffer := make([]byte, 10000)

	for {
		numBytes, err := s.connection.Read(buffer)
		if err != nil && strings.Contains(err.Error(), "use of closed network connection") {
			break
		}

		rawMetrics := buffer[0:numBytes]
		splitMetrics := bytes.Split(rawMetrics, []byte("\n"))

		for _, rawMetric := range splitMetrics {
			rawMetric = bytes.TrimSpace(rawMetric)
			if len(rawMetric) == 0 {
				continue
			}
			metrics := parse(string(rawMetric))
			for _, metric := range metrics {
				s.recordMetric(metric)
			}
		}
	}
}

func (s *FakeStatsd) close() {
	_ = s.connection.Close()
}

func parse(raw string) []Metric {
	nameAndValues, raw, ok := strings.Cut(raw, "|")
	if !ok {
		return nil
	}

	name, rawValues, ok := strings.Cut(nameAndValues, ":")
	if !ok {
		return nil
	}

	values := strings.Split(rawValues, ":")

	metricType, raw, ok := strings.Cut(raw, "|")
	if !ok {
		return nil
	}

	var tags []string

	for len(raw) > 0 {
		var optionalField string
		optionalField, raw, _ = strings.Cut(raw, "|")
		if strings.HasPrefix(optionalField, "#") {
			tags = strings.Split(optionalField[1:], ",")
		}
	}

	metrics := make([]Metric, 0, len(values))

	for _, value := range values {
		metrics = append(metrics, Metric{
			Name:  name,
			Type:  metricType,
			Value: value,
			Tags:  slices.Clone(tags),
		})
	}

	return metrics
}
