package auth

import "testing"

func TestLimitsForKeepsProductionStrict(t *testing.T) {
	strict := limitsFor(false)
	if strict.login != 10 || strict.second != 20 || strict.failures != 5 {
		t.Fatalf("strict limits changed: %+v", strict)
	}
	if loose := limitsFor(true); loose.login != 100 || loose.failures != 100 {
		t.Fatalf("loose limits: %+v", loose)
	}
}
