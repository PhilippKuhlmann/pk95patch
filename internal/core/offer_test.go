package core

import (
	"testing"

	"pk95patch/internal/vuln"
)

// Only what an update can close here counts as fixable, also for findings kept from before.
func TestOffer(t *testing.T) {
	shared := []vuln.Finding{{ID: "A", Severity: vuln.SevCritical, Fixed: "3.5.7"}, {ID: "B", Severity: vuln.SevHigh}}
	sw := SoftwareRisk{Found: vuln.Found{NoSource: true}, Vulns: shared, Counts: map[string]int{vuln.SevCritical: 1, vuln.SevHigh: 1}, FixCounts: map[string]int{vuln.SevCritical: 1}, Fixable: 1}
	sw.offer()
	var v VulnCounts
	for _, f := range sw.Vulns {
		v.add(f)
	}
	if sw.Fixable != 0 || sw.FixCounts[vuln.SevCritical] != 0 || sw.Counts[vuln.SevCritical] != 1 || sw.Vulns[0].Unoffered != "3.5.7" || v.Critical != 0 || v.OpenCritical != 1 || v.OpenHigh != 1 {
		t.Errorf("left over: %+v %+v", sw, v)
	}
	if shared[0].Fixed == "" {
		t.Error("the list of another entry was changed")
	}
	sw.NoSource = false // the source is back
	sw.offer()
	if sw.Fixable != 1 || sw.Vulns[0].Fixed != "3.5.7" || sw.Vulns[0].Unoffered != "" || sw.Vulns[1].Fixed != "" {
		t.Errorf("offered again: %+v", sw)
	}
}
