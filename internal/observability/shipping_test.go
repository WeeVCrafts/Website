package observability

import (
	"errors"
	"sync"
	"testing"
)

func TestConcurrentAggregate(t *testing.T) {
	start, before := Snapshot()
	var wg sync.WaitGroup
	for i := range 100 {
		wg.Go(func() {
			var err error
			if i%2 == 0 {
				err = errors.New("private error detail")
			}
			Observe(MobileQuote, err)
		})
	}
	wg.Wait()
	now, after := Snapshot()
	if after[MobileQuote].LastIssue != "Other request failure" || after[MobileQuote].LastIssueAt == "" || start != now || after[MobileQuote].Attempts-before[MobileQuote].Attempts != 100 || after[MobileQuote].Failures-before[MobileQuote].Failures != 50 {
		t.Fatal(after)
	}
}
