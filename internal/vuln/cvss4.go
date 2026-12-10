package vuln

import (
	"math"
	"strings"
)

// CVSS v4.0 has no formula: a vector falls into one of several groups ("macro vectors") with a
// given score, and its distance to the worst vector of the group lowers that score. Tables and
// method follow the reference implementation https://github.com/FIRSTdotorg/cvss-v4-calculator,
// reduced to the base score:
//
// Copyright (c) 2023 FIRST.ORG, Inc., Red Hat, and contributors
//
// Redistribution and use in source and binary forms, with or without
// modification, are permitted provided that the following conditions are met:
//
// 1. Redistributions of source code must retain the above copyright notice, this
//    list of conditions and the following disclaimer.
//
// 2. Redistributions in binary form must reproduce the above copyright notice,
//    this list of conditions and the following disclaimer in the documentation
//    and/or other materials provided with the distribution.
//
// THIS SOFTWARE IS PROVIDED BY THE COPYRIGHT HOLDERS AND CONTRIBUTORS "AS IS"
// AND ANY EXPRESS OR IMPLIED WARRANTIES, INCLUDING, BUT NOT LIMITED TO, THE
// IMPLIED WARRANTIES OF MERCHANTABILITY AND FITNESS FOR A PARTICULAR PURPOSE ARE
// DISCLAIMED. IN NO EVENT SHALL THE COPYRIGHT HOLDER OR CONTRIBUTORS BE LIABLE
// FOR ANY DIRECT, INDIRECT, INCIDENTAL, SPECIAL, EXEMPLARY, OR CONSEQUENTIAL
// DAMAGES (INCLUDING, BUT NOT LIMITED TO, PROCUREMENT OF SUBSTITUTE GOODS OR
// SERVICES; LOSS OF USE, DATA, OR PROFITS; OR BUSINESS INTERRUPTION) HOWEVER
// CAUSED AND ON ANY THEORY OF LIABILITY, WHETHER IN CONTRACT, STRICT LIABILITY,
// OR TORT (INCLUDING NEGLIGENCE OR OTHERWISE) ARISING IN ANY WAY OUT OF THE USE
// OF THIS SOFTWARE, EVEN IF ADVISED OF THE POSSIBILITY OF SUCH DAMAGE.

// cvss4Level is one level of a class of metrics: its worst vectors (values in the order of the
// metrics) and its depth in severity steps.
type cvss4Level struct {
	worst []string
	depth float64
}

// The classes: access (AV, PR, UI), complexity (AC, AT), impact on the vulnerable system
// (VC, VI, VA) and on others (SC, SI, SA), worst level first.
var (
	cvss4Access     = []cvss4Level{{[]string{"NNN"}, 1}, {[]string{"ANN", "NLN", "NNP"}, 4}, {[]string{"PNN", "ALP"}, 5}}
	cvss4Complexity = []cvss4Level{{[]string{"LN"}, 1}, {[]string{"HN", "LP"}, 2}}
	cvss4Impact     = []cvss4Level{{[]string{"HHH"}, 7}, {[]string{"LHH", "HLH"}, 8}, {[]string{"LLL"}, 10}}
	cvss4Others     = []cvss4Level{{[]string{"HHH"}, 5}, {[]string{"LLL"}, 4}}
)

// cvss4Scores: the score of a group by the levels [access][complexity][impact][others].
var cvss4Scores = [3][2][3][2]float64{
	{{{10, 9.3}, {9.3, 8.8}, {7.9, 6.9}}, {{9.5, 9.2}, {9.2, 8.4}, {7.1, 6.3}}},
	{{{9.4, 8.7}, {8.6, 7.2}, {6.5, 5.3}}, {{9, 7.7}, {7.4, 6.1}, {5.8, 2.3}}},
	{{{8.6, 7}, {7.2, 5.3}, {4.7, 2.4}}, {{7.3, 5.4}, {6.1, 4.6}, {2.4, 1}}},
}

// cvss4Next: the score the impact class falls to within a group (same indexes; the lowest impact
// level has none). It belongs to groups only vectors with environmental metrics reach.
var cvss4Next = [3][2][2][2]float64{
	{{{9.6, 9}, {9.2, 8}}, {{9.2, 8.4}, {8.2, 7}}},
	{{{8.9, 7.5}, {7.6, 5.7}}, {{7.7, 6.6}, {5.9, 5.2}}},
	{{{7.4, 5.4}, {5.7, 3.6}}, {{6.1, 4.6}, {5.1, 1.8}}},
}

// CVSS4 computes the base score of a CVSS v4.0 vector. Like CVSS3 it leaves out what depends on
// time or place (threat and environmental metrics): "no exploit known" may be outdated tomorrow.
func CVSS4(vector string) (float64, bool) {
	parts := strings.Split(vector, "/")
	if parts[0] != "CVSS:4.0" {
		return 0, false
	}
	m := map[string]string{}
	for _, p := range parts[1:] {
		k, v, _ := strings.Cut(p, ":")
		m[k] = v
	}
	// values of the metrics in a class, checked against the allowed ones
	valid := true
	class := func(metrics ...string) string {
		out := ""
		for _, kv := range metrics {
			k, allowed, _ := strings.Cut(kv, ":")
			if len(m[k]) != 1 || !strings.Contains(allowed, m[k]) {
				valid = false
			}
			out += m[k]
		}
		return out
	}
	access := class("AV:NALP", "PR:NLH", "UI:NPA")
	complexity := class("AC:LH", "AT:NP")
	impact := class("VC:HLN", "VI:HLN", "VA:HLN")
	others := class("SC:HLN", "SI:HLN", "SA:HLN")
	if !valid {
		return 0, false
	}
	if impact+others == "NNNNNN" {
		return 0, true
	}

	a, c, i, o := 2, 1, 2, 1
	switch {
	case access == "NNN":
		a = 0
	case strings.Contains(access, "N") && access[0] != 'P':
		a = 1
	}
	if complexity == "LN" {
		c = 0
	}
	switch {
	case strings.HasPrefix(impact, "HH"):
		i = 0
	case strings.Contains(impact, "H"):
		i = 1
	}
	if strings.Contains(others, "H") {
		o = 0
	}

	// the mean of the distances, each as its share of the way to the next lower group
	value := cvss4Scores[a][c][i][o]
	sum, n := 0.0, 1.0 // 1: the exploit maturity always has a lower group, at distance 0
	add := func(next float64, level cvss4Level, values string, orders ...string) {
		n++
		sum += (value - next) * cvss4Distance(values, level, orders) / level.depth
	}
	if a < 2 {
		add(cvss4Scores[a+1][c][i][o], cvss4Access[a], access, "NALP", "NLH", "NPA")
	}
	if c < 1 {
		add(cvss4Scores[a][c+1][i][o], cvss4Complexity[c], complexity, "LH", "NP")
	}
	if i < 2 {
		add(cvss4Next[a][c][i][o], cvss4Impact[i], impact, "HLN", "HLN", "HLN")
	}
	if o < 1 {
		add(cvss4Scores[a][c][i][o+1], cvss4Others[o], others, "HLN", "HLN", "HLN")
	}
	// the small addend keeps x.x5 from being rounded down because of binary fractions
	return math.Round((math.Max(value-sum/n, 0)+1e-6)*10) / 10, true
}

// cvss4Distance counts the severity steps between values and the first worst vector of the level
// that is at least as severe in every metric. orders lists the values of each metric, worst first.
func cvss4Distance(values string, level cvss4Level, orders []string) float64 {
next:
	for _, w := range level.worst {
		sum := 0
		for k, order := range orders {
			d := strings.IndexByte(order, values[k]) - strings.IndexByte(order, w[k])
			if d < 0 {
				continue next
			}
			sum += d
		}
		return float64(sum)
	}
	return 0
}
