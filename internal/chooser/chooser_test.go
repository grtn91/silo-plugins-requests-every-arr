package chooser

import "testing"

func TestOfNormalizesAndDefaultsToAdmin(t *testing.T) {
	cfg := map[string]any{"a": " Requester ", "b": "approver", "c": "boss", "d": 3}
	for field, want := range map[string]string{"a": Requester, "b": Approver, "c": Admin, "d": Admin, "missing": Admin} {
		if got := Of(cfg, field); got != want {
			t.Errorf("Of(%q) = %q, want %q", field, got, want)
		}
	}
}

func TestFieldErrors(t *testing.T) {
	cfg := map[string]any{"ok": "admin", "empty": "", "bad": "boss", "num": 1.0}
	errs := FieldErrors(cfg, "ok", "empty", "bad", "num", "missing")
	if len(errs) != 2 || errs["bad"] == "" || errs["num"] == "" {
		t.Fatalf("FieldErrors = %v, want errors for bad and num only", errs)
	}
}

func TestRequireAdmin(t *testing.T) {
	cfg := map[string]any{"a": "requester", "b": "admin"}
	errs := RequireAdmin(cfg, "no", "a", "b", "c")
	if len(errs) != 1 || errs["a"] != "no" {
		t.Fatalf("RequireAdmin = %v, want only a", errs)
	}
}
