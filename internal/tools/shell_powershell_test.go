package tools

import (
	"strings"
	"testing"
)

func TestPowershellPayloadResetsLastExitCode(t *testing.T) {
	got := powershellPayload("Get-ChildItem", "__END__")
	if !strings.Contains(got, "$global:LASTEXITCODE = 0") {
		t.Fatalf("missing LASTEXITCODE reset: %s", got)
	}
	if !strings.Contains(got, "if ($?) { $__dsh_rc = 0 }") {
		t.Fatalf("should prefer $?: %s", got)
	}
	// Sticky LASTEXITCODE must not win over a successful $? .
	if strings.Contains(got, "if ($LASTEXITCODE -ne $null -and $LASTEXITCODE -ne 0) { $__dsh_rc = $LASTEXITCODE } elseif (-not $?)") {
		t.Fatalf("old sticky LASTEXITCODE order still present: %s", got)
	}
}
