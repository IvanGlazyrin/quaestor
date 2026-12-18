package laravelgo

import (
	"os"
	"regexp"
	"strconv"
	"testing"
)

// The TS contract is the single source of the version number: spec/inertia-contract.ts
// declares CONTRACT_VERSION, and every adapter must agree with it (RISK_REGISTER R21/R23).
func TestContractVersionMatchesSpec(t *testing.T) {
	raw, err := os.ReadFile("../../spec/inertia-contract.ts")
	if err != nil {
		t.Fatalf("read spec contract: %v", err)
	}
	m := regexp.MustCompile(`CONTRACT_VERSION\s*=\s*(\d+)`).FindSubmatch(raw)
	if m == nil {
		t.Fatal("CONTRACT_VERSION is not declared in spec/inertia-contract.ts")
	}
	want, err := strconv.Atoi(string(m[1]))
	if err != nil {
		t.Fatalf("parse CONTRACT_VERSION: %v", err)
	}
	if ContractVersion != want {
		t.Fatalf("go ContractVersion = %d, spec CONTRACT_VERSION = %d", ContractVersion, want)
	}
}
