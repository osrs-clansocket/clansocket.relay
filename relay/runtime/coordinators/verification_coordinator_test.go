package coordinators

import "testing"

func TestVerifierResolvesTheRequestedRSN(t *testing.T) {
	verifier := NewVerifier()
	id, result := verifier.Open("varietyz", "Ze Zima")

	if !verifier.Complete(id, "varietyz", "ze_zima", "hash-1") {
		t.Fatal("a matching rsn from the same clan did not resolve the request")
	}

	res := <-result
	if res.RSN != "ze_zima" || res.AccountHash != "hash-1" {
		t.Fatalf("the verification resolved to %+v, want {ze_zima hash-1}", res)
	}
}

func TestVerifierRefusesAnRSNMismatch(t *testing.T) {
	verifier := NewVerifier()
	id, result := verifier.Open("varietyz", "Zezima")

	if verifier.Complete(id, "varietyz", "Impostor", "hash-2") {
		t.Fatal("a different rsn resolved the request")
	}
	select {
	case <-result:
		t.Fatal("a result was delivered for a mismatched rsn")
	default:
	}
}

func TestVerifierRefusesAClanMismatch(t *testing.T) {
	verifier := NewVerifier()
	id, _ := verifier.Open("varietyz", "Zezima")

	if verifier.Complete(id, "other-clan", "Zezima", "hash-3") {
		t.Fatal("a response from another clan resolved the request")
	}
}

func TestClanlessVerificationResolvesFromAnyClan(t *testing.T) {
	verifier := NewVerifier()
	id, result := verifier.OpenAnyClan("Zezima")

	if !verifier.Complete(id, "", "Zezima", "hash-6") {
		t.Fatal("a clanless player could not confirm a clanless verification")
	}
	if res := <-result; res.AccountHash != "hash-6" {
		t.Fatalf("the clanless verification resolved to %+v, want hash-6", res)
	}
}

func TestVerifierKeepsARequestARefusedAnswerNamed(t *testing.T) {
	verifier := NewVerifier()
	id, result := verifier.Open("varietyz", "Zezima")

	if verifier.Complete(id, "other-clan", "Zezima", "hash-7") {
		t.Fatal("a response from another clan resolved the request")
	}
	if verifier.Complete(id, "varietyz", "Impostor", "hash-8") {
		t.Fatal("a different rsn resolved the request")
	}
	if !verifier.Complete(id, "varietyz", "Zezima", "hash-9") {
		t.Fatal("a refused answer ended a request that waited for its player")
	}
	if res := <-result; res.AccountHash != "hash-9" {
		t.Fatalf("the verification resolved to %+v, want hash-9", res)
	}
}

func TestVerifierRefusesAnUnknownRequest(t *testing.T) {
	verifier := NewVerifier()
	if verifier.Complete(999, "varietyz", "Zezima", "hash-4") {
		t.Fatal("an unknown request id resolved a verification")
	}
}

func TestVerifierResolvesEachRequestOnce(t *testing.T) {
	verifier := NewVerifier()
	id, _ := verifier.Open("varietyz", "Zezima")

	if !verifier.Complete(id, "varietyz", "Zezima", "hash-5") {
		t.Fatal("a matching response did not resolve the request")
	}
	if verifier.Complete(id, "varietyz", "Zezima", "hash-5") {
		t.Fatal("the same request resolved a second time")
	}
}
