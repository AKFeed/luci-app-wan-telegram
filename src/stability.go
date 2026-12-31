package main

import (
	"crypto/sha256"
	"encoding/hex"
	"slices"
	"strconv"
	"strings"
)

// Keep history tied to the endpoint and credentials, independent of display
// name, position in the subscription and rank in the previous scan.
func historyKey(n Node) string {
	key := strings.ToLower(n.Server) + "\x00" + strconv.Itoa(n.Port) + "\x00" + strings.ToLower(n.TLS.Name) + "\x00" + n.UUID
	sum := sha256.Sum256([]byte(key))
	return hex.EncodeToString(sum[:])
}

func validSeries(series []int64) bool {
	if len(series) == 0 || len(series) > sampleLimit || len(series)%probeRounds != 0 {
		return false
	}
	for _, ms := range series {
		if ms < 0 || ms > 60000 {
			return false
		}
	}
	return true
}

func extendHistory(samples []measured, prior map[string][]int64) {
	for i, s := range samples {
		old := prior[historyKey(s.Node)]
		if !validSeries(old) {
			continue
		}
		keep := old[max(0, len(old)+probeRounds-sampleLimit):]
		series := make([]int64, 0, len(keep)+probeRounds)
		samples[i].Times = append(append(series, keep...), s.Times...)
	}
}

// Only retain current candidates, always including all selected servers.
// The list and the measurements are committed together in the routes file.
func retainHistory(samples []measured, selected []Node) map[string][]int64 {
	priority := make(map[string]bool)
	for _, n := range selected {
		priority[historyKey(n)] = true
	}
	h := make(map[string][]int64, min(historyLimit, len(samples)))
	free := historyLimit - len(priority)
	for _, s := range samples {
		key := historyKey(s.Node)
		if !priority[key] {
			if free == 0 {
				continue
			}
			free--
		}
		h[key] = s.Times
	}
	return h
}

type quality struct {
	Hits, Misses   int
	MS, Peak, Cost int64
	Grade          string
}

type stats struct {
	hits                    int
	median, peak, deviation int64
}

func summarize(series []int64) stats {
	var storage [sampleLimit]int64
	times := storage[:0]
	for _, ms := range series {
		if ms > 0 {
			times = append(times, ms)
		}
	}
	n := len(times)
	if n == 0 {
		return stats{}
	}
	slices.Sort(times)
	s := stats{hits: n, median: (times[(n-1)/2] + times[n/2]) / 2, peak: times[n-1]}
	// Mean absolute distance to the median, so even one spike counts.
	for _, ms := range times {
		s.deviation += max(ms-s.median, s.median-ms)
	}
	s.deviation /= int64(n)
	return s
}

func assess(series []int64) quality {
	recent := summarize(series[max(0, len(series)-probeRounds):])
	q := quality{Hits: recent.hits, MS: recent.median, Peak: recent.peak}
	if q.Hits < 2 {
		return q
	}
	full := recent
	if len(series) > probeRounds {
		full = summarize(series)
	}
	q.Misses = len(series) - full.hits
	spread := (recent.deviation + full.deviation) / 2
	q.Cost = q.MS + 2*spread + int64(probeTimeoutMS*q.Misses)/int64(len(series))
	switch {
	case recent.hits < probeRounds || q.Misses*5 >= len(series) || spread*100 > 35*q.MS:
		q.Grade = "low"
	case q.Misses > 0 || spread*100 > 15*q.MS:
		q.Grade = "medium"
	default:
		q.Grade = "high"
	}
	return q
}

// Keep lossless candidates ahead of recovered ones. Low stability can
// only fill vacancies after both groups have been checked against the chat.
func (q quality) tier() int {
	switch {
	case q.Grade == "low":
		return 2
	case q.Misses > 0:
		return 1
	default:
		return 0
	}
}

// Use a single score per candidate so sorting stays transitive even with
// a 5% preference for existing routes. A medium needs to beat a high by
// more than 20% after that adjustment. Keep the common scale unrounded.
func (s measured) rankCost() int64 {
	cost := s.Cost * 100
	if s.retained {
		cost = s.Cost * 95
	}
	if s.Grade == "medium" {
		return cost * 5
	}
	return cost * 4
}
