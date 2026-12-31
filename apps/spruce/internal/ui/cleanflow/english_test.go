package cleanflow

import (
	"errors"
	"testing"

	"spruce/apps/spruce/internal/app"
	"spruce/apps/spruce/internal/engine/cleanup"
)

// The safety texts say in English what they say in Chinese, for one item and for several.
func TestSafetyTextsInEnglish(t *testing.T) {
	macWording(t)
	cats := []cleanup.Category{planCategory("p", cleanup.DeletePermanent, 1_000_000, 1_000_000), planCategory("t", cleanup.DeleteTrash, 1_000_000, 1_000_000),
		{ID: "trash", Kind: cleanup.KindTrash, Deletion: cleanup.DeletePermanent, Items: []cleanup.Item{{ID: "trash"}}}}
	p1, p2 := map[string]struct{}{"p-0": {}}, map[string]struct{}{"p-0": {}, "p-1": {}}
	t1, t2 := map[string]struct{}{"t-0": {}}, map[string]struct{}{"t-0": {}, "t-1": {}}
	confirm := func(sel Selection) string { return CleanConfirmation("en", cats, sel).Message }
	for got, want := range map[string]string{
		confirm(Selection{"t": t1}):          "This will clean up 1 item, 1 MB in total. It will be moved to the Trash and can be put back at any time.",
		confirm(Selection{"t": t2}):          "This will clean up 2 items, 2 MB in total. They will be moved to the Trash and can be put back at any time.",
		confirm(Selection{"p": p1}):          "This will clean up 1 item, 1 MB in total. Once deleted, it can't be recovered.",
		confirm(Selection{"p": p2}):          "This will clean up 2 items, 2 MB in total. Once deleted, they can't be recovered.",
		confirm(Selection{"p": p1, "t": t1}): "This will clean up 2 items, 2 MB in total. 1 of them will be permanently deleted and can't be recovered; the rest will be moved to the Trash.",
		confirm(Selection{"p": p2, "t": t1}): "This will clean up 3 items, 3 MB in total. 2 of them will be permanently deleted and can't be recovered; the rest will be moved to the Trash.",

		TrashLine("en", app.TrashInfo{Items: 1, Bytes: 2_000_000}, nil):                 "The 1 item in the Trash (2 MB) will be permanently deleted and can't be recovered.",
		TrashLine("en", app.TrashInfo{Items: 12, Bytes: 2_000_000}, nil):                "The 12 items in the Trash (2 MB) will be permanently deleted and can't be recovered.",
		TrashLine("en", app.TrashInfo{Items: 1, Bytes: 2_000_000, Restorable: 1}, nil):  "The 1 item in the Trash (2 MB) will be permanently deleted and can't be recovered. Of these, Spruce moved 1 to the Trash; after emptying, it can no longer be put back where it was.",
		TrashLine("en", app.TrashInfo{Items: 12, Bytes: 2_000_000, Restorable: 3}, nil): "The 12 items in the Trash (2 MB) will be permanently deleted and can't be recovered. Of these, Spruce moved 3 to the Trash; after emptying, they can no longer be put back where they were.",
		TrashLine("en", app.TrashInfo{}, errors.New("x")):                               "Everything in the Trash will be permanently deleted and can't be recovered.",
		EmptyTrashConfirm("en", "").Title:                                               "Empty the Trash?",

		CleanSub("en", cats, Selection{"p": p1}):                         "1 item",
		CleanSub("en", cats, Selection{"p": p2}):                         "2 items",
		CleanSub("en", cats, Selection{"p": p1, "trash": {"trash": {}}}): "1 item, and emptying the Trash",
		CleanSub("en", cats, Selection{"p": p2, "trash": {"trash": {}}}): "2 items, and emptying the Trash",
		CleanSub("en", cats, Selection{"trash": {"trash": {}}}):          "Emptying the Trash",

		DeniedText("en", 1): "Spruce doesn't have permission to read 1 location, so the results may be incomplete",
		DeniedText("en", 3): "Spruce doesn't have permission to read 3 locations, so the results may be incomplete",

		StaleText("en", nil, "no access", true): "This check didn't finish: no access",
		StaleText("en", nil, "", false):         "No check results yet",
		StaleText("en", nil, "", true):          "Check again before you clean",
	} {
		if got != want {
			t.Errorf("%q\nwant %q", got, want)
		}
	}
}

// CleanPlanDialog speaks the language asked for.
func TestCleanPlanDialogLanguage(t *testing.T) {
	cats := []cleanup.Category{planCategory("p", cleanup.DeletePermanent, 1)}
	sel := SelectAll(NothingSelected, cats)
	if d := CleanPlanDialog("zh-Hans", cats, sel); d.Title != "确认清理" || d.ConfirmLabel != "清理" || !d.Danger {
		t.Errorf("%+v", d)
	}
	if d := CleanPlanDialog("en", cats, sel); d.Title != "Confirm cleanup" || d.ConfirmLabel != "Clean" || !d.Danger {
		t.Errorf("%+v", d)
	}
}
