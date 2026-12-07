package spacecattest_test

import (
	"context"
	"testing"

	"github.com/aifoundry-org/spacecat/client"
	"github.com/aifoundry-org/spacecat/spacecattest"
)

// The service's socket is the agent of its user; Person is a second door
// through which a named person acts, as they would in the viewer.
func TestDoors(t *testing.T) {
	ctx := context.Background()
	svc := spacecattest.Start(t, "ann")
	who := func(socket string) (me struct {
		Name  string
		Agent bool
	}) {
		t.Helper()
		if err := client.Dial(socket).Do(ctx, "GET", "/api/me", nil, &me); err != nil {
			t.Fatal(err)
		}
		return me
	}
	if me := who(svc.Socket); me.Name != "ann" || !me.Agent {
		t.Fatalf("socket: %+v", me)
	}
	if me := who(svc.Person("bob")); me.Name != "bob" || me.Agent {
		t.Fatalf("person: %+v", me)
	}
}
