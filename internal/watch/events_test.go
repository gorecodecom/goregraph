package watch

import (
	"testing"
	"time"
)

func TestCheckDueWithAndWithoutNativeEvents(t *testing.T) {
	now := time.Now()
	deadline := now.Add(time.Second)
	changes := make(chan struct{}, 1)
	if checkDue(now, deadline, changes) || checkDue(now, deadline, nil) {
		t.Fatal("checked before the idle deadline without an event")
	}
	changes <- struct{}{}
	if !checkDue(now, deadline, changes) {
		t.Fatal("an event must wake the watcher before the idle deadline")
	}
	if checkDue(now, deadline, changes) {
		t.Fatal("a consumed event must not trigger another check")
	}
	if !checkDue(deadline, deadline, changes) || !checkDue(deadline, deadline, nil) {
		t.Fatal("a periodic check must occur at the deadline in both modes")
	}
}
