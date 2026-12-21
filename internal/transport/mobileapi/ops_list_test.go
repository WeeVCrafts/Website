package mobileapi

import (
	"encoding/json"
	"github.com/wecratfs/commerce/internal/ports"
	"testing"
)

func TestDeliveryExceptionsEmptyQueueContract(t *testing.T) {
	var cases []ports.DeliveryException
	b, err := json.Marshal(opsList(cases))
	if err != nil || string(b) != "[]" {
		t.Fatalf("empty delivery exceptions: %s %v", b, err)
	}
	cases = append(cases, ports.DeliveryException{OrderID: 7, CanResolve: true})
	if got := opsList(cases); len(got) != 1 || got[0] != cases[0] {
		t.Fatal("changed delivery exception")
	}
}
