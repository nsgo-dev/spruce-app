package taskresult

import "testing"

func TestReasonValid(t *testing.T) {
	for _, r := range []Reason{"", ReasonFullDiskAccess, ReasonAlreadyDone, ReasonSkipped, ReasonUncertain} {
		if !r.Valid() {
			t.Errorf("%q is not valid", r)
		}
	}
	for _, r := range []Reason{"done", "已跳过"} {
		if r.Valid() {
			t.Errorf("%q is valid", r)
		}
	}
}
