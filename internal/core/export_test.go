package core

// PlanHostForTest exposes planHost to the external tests.
func (c *Core) PlanHostForTest(hostID string) bool { return c.planHost(hostID) }

// FetchFailureForTest exposes fetchFailure.
func FetchFailureForTest(log string) string { return fetchFailure(log) }
