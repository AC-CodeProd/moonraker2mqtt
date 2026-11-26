//go:build natiu || tinygo

package mqtt

import "time"

// These promoted methods preserve every setter call/result. Read setters may
// be used by idle polling; only the first ERROR is recorded, never nominal polls.
func (c *packetConn) SetWriteDeadline(t time.Time) error {
	err := c.setWriteDeadline(t)
	if TransportDiagnostics == "true" && err != nil {
		c.observeWrite(4, 0, 0, time.Until(t).Nanoseconds(), err, true)
	}
	return err
}

func (c *packetConn) setWriteDeadline(t time.Time) error {
	c.deadlineMu.Lock()
	defer c.deadlineMu.Unlock()
	return c.setWriteDeadlineLocked(t)
}

func (c *packetConn) setWriteDeadlineLocked(t time.Time) error {
	if !c.shutdownCap.IsZero() && (t.IsZero() || c.shutdownCap.Before(t)) {
		t = c.shutdownCap
	}
	if err := c.Conn.SetWriteDeadline(t); err != nil {
		return err
	}
	c.writeDeadline = t
	return nil
}

// limitWrites also reaches a Write already holding the packet mutex.
func (c *packetConn) limitWrites(cap time.Time) error {
	c.deadlineMu.Lock()
	defer c.deadlineMu.Unlock()
	c.shutdownCap = cap
	if !c.writeDeadline.IsZero() && !cap.Before(c.writeDeadline) {
		return nil // never extend the existing deadline
	}
	return c.setWriteDeadlineLocked(cap)
}

func (c *packetConn) SetReadDeadline(t time.Time) error {
	err := c.Conn.SetReadDeadline(t)
	if TransportDiagnostics == "true" && err != nil {
		c.observeWrite(5, 0, 0, time.Until(t).Nanoseconds(), err, true)
	}
	return err
}
func (c *packetConn) SetDeadline(t time.Time) error {
	// The two combined setters belong only to the pre-budget MQTT handshake.
	c.deadlineMu.Lock()
	defer c.deadlineMu.Unlock()
	err := c.Conn.SetDeadline(t)
	if err == nil {
		c.writeDeadline = t
	}
	if TransportDiagnostics == "true" && err != nil {
		c.observeWrite(6, 0, 0, time.Until(t).Nanoseconds(), err, true)
	}
	return err
}
