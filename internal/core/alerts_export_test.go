package core

// AlertTickForTest is one round of the alert loop, with its deliveries.
func (c *Core) AlertTickForTest() {
	c.flushAlerts()
	c.alerts.wg.Wait()
	c.maybeDigest()
	c.maybeReport()
	c.alerts.wg.Wait()
}
