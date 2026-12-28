package main

import (
	"testing"
	"time"
)

func TestCanaryTracksOutOfOrderLiveRows(t *testing.T) {
	now := time.Now()
	c := canary{sent: []time.Time{now, now, now}, pending: 3, measuredFrom: 1}
	err := c.observe(frame{at: now.Add(time.Second), data: []byte(`<pre data-sequence="2"></pre><pre data-sequence="0"></pre><pre data-sequence="2"></pre>`)})
	if err != nil || c.oldest != 1 || c.pending != 1 || c.duplicates != 1 || len(c.latencies) != 1 {
		t.Fatalf("probe or duplicate counted as a measured delivery: %+v, %v", c, err)
	}
	err = c.observe(frame{at: now.Add(maxLag + time.Millisecond), data: []byte(`<pre data-sequence="1"></pre>`)})
	if err == nil {
		t.Fatal("a late delivery must stop the test")
	}
}
