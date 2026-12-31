package sysinfo

import "testing"

func TestPageCount(t *testing.T) {
	const vmstat = "nr_free_pages 5\npgpgin 900\npgpgout 800\npswpin 12\npswpout 34\npswpout_other 7"
	if got := pageCount(vmstat); got == nil || *got != (PageCount{In: 12, Out: 34}) {
		t.Errorf("got %+v", got)
	}
	if got := pageCount("pswpin 12\n"); got != nil {
		t.Errorf("half of the counters gave %+v", got)
	}
}
