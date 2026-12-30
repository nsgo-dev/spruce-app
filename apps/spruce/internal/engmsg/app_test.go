package engmsg

import (
	"maps"
	"slices"
	"strings"
	"testing"
	"unicode"

	"spruce/apps/spruce/internal/engine/msg"
	"spruce/apps/spruce/internal/ui/format"
)

// TestAppMessages: what the controllers say reads as a sentence in both languages, with the count of one and of several, and tells the same about what was deleted, moved, left in place or cannot be undone.
func TestAppMessages(t *testing.T) {
	zhTrash, enTrash, enFiles, zhFiles := format.In("zh-Hans").Trash(), format.In("en").Trash(), format.In("en").FileManager(), format.In("zh-Hans").FileManager()
	caches := msg.Raw("Caches")
	for _, c := range []struct {
		key    string
		args   msg.Args
		zh, en string
	}{
		{"outcomeCleaned", msg.Args{"title": caches, "cleaned": 1, "failed": 0}, "Caches：已清理 1 项", "Caches: cleaned 1 item"},
		{"outcomeCleaned", msg.Args{"title": caches, "cleaned": 34, "failed": 1}, "Caches：已清理 34 项，1 项未能处理", "Caches: cleaned 34 items, 1 item couldn't be processed"},
		{"outcomeCleaned", msg.Args{"title": caches, "cleaned": 12345, "failed": 2}, "Caches：已清理 12345 项，2 项未能处理", "Caches: cleaned 12,345 items, 2 items couldn't be processed"},
		{"outcomeTrashed", msg.Args{"title": caches, "trashed": 1, "failed": 0}, "Caches：已移到" + zhTrash + " 1 项", "Caches: moved 1 item to the " + enTrash},
		{"outcomeCleanedTrashed", msg.Args{"title": caches, "cleaned": 1, "trashed": 2, "failed": 3}, "Caches：已清理 1 项，已移到" + zhTrash + " 2 项，3 项未能处理", "Caches: cleaned 1 item, moved 2 items to the " + enTrash + ", 3 items couldn't be processed"},
		{"outcomeFailed", msg.Args{"title": msg.New("app.sourceDevJunk", nil), "failed": 1}, "开发者垃圾：1 项未能处理", "Developer junk: 1 item couldn't be processed"},
		{"cardCleaned", msg.Args{"title": caches, "count": 1, "size": "17.2 GB"}, "Caches：已清理 1 项，释放 17.2 GB", "Caches: cleaned 1 item, freed 17.2 GB"},
		{"cardCleaned", msg.Args{"title": msg.New("app.cleanAll", nil), "count": 6, "size": "17.2 GB"}, "全部清理：已清理 6 项，释放 17.2 GB", "Clean all: cleaned 6 items, freed 17.2 GB"},
		{"ruleTook", msg.Args{"rule": caches, "count": 2, "size": "1 GB"}, "Caches：2 项（1 GB）", "Caches: 2 items (1 GB)"},
		{"itemReason", msg.Args{"path": "~/x", "reason": msg.New("app.moveDenied", nil)}, "~/x：没有权限移动这个项目", "~/x: No permission to move this item"},
		{"moreFailed", msg.Args{"count": 1}, "另有 1 项未能处理", "1 more item couldn't be processed"},
		{"moreFailed", msg.Args{"count": 3}, "另有 3 项未能处理", "3 more items couldn't be processed"},
		{"deletedNotRestorable", msg.Args{"count": 1}, "这次清理里直接删除的 1 项无法放回", "1 item this cleanup deleted permanently can't be put back"},
		{"deletedNotRestorable", msg.Args{"count": 5}, "这次清理里直接删除的 5 项无法放回", "5 items this cleanup deleted permanently can't be put back"},
		{"moreNotRestored", msg.Args{"count": 1}, "另有 1 项没能放回", "1 more item couldn't be put back"},
		{"moreNotRestored", msg.Args{"count": 2}, "另有 2 项没能放回", "2 more items couldn't be put back"},
		{"restoreStopped", nil, "放回在中途停止，其余项目还在" + zhTrash + "里", "Putting items back stopped partway; the remaining items are still in the " + enTrash},
		{"restoreExpired", nil, "这条记录已经不能放回原处了", "The items in this record can no longer be put back"},
		{"recoveredTrashed", msg.Args{"count": 1}, "已移到" + zhTrash + " 1 项", "Moved 1 item to the " + enTrash},
		{"recoveredDeleted", msg.Args{"count": 2}, "已删除 2 项", "Deleted 2 items"},
		{"movedItem", msg.Args{"path": "~/a"}, "已移到" + zhTrash + "：~/a", "Moved to the " + enTrash + ": ~/a"},
		{"moreMoved", msg.Args{"count": 1}, "另有 1 项已移到" + zhTrash, "1 more item was moved to the " + enTrash},
		{"moreMoved", msg.Args{"count": 2}, "另有 2 项已移到" + zhTrash, "2 more items were moved to the " + enTrash},
		{"lockedTopLevel", nil, "个人文件夹和磁盘最上一层的项目请在" + zhFiles + "中处理", "Use " + enFiles + " for items at the top level of your home folder or a disk"},
		{"lockedSystem", nil, "这是系统位置，Spruce 不会移动这里的项目", "This is a system location; Spruce doesn't move items here"},
		{"lockedProtected", nil, "这是系统或个人文件夹的固定位置，不能移走", "This is a fixed location of the system or your home folder and can't be moved"},
		{"cleanStopped", nil, "清理在中途停止，其余项目没有改动", "Cleaning stopped partway; the remaining items weren't changed"},
		{"cleaningElsewhere", nil, "另一个 Spruce 正在清理，请稍后再试", "Another Spruce is cleaning; try again later"},
		{"dataUnwritable", nil, "无法写入 Spruce 的数据文件夹，没有开始清理。请检查磁盘空间和文件夹权限。", "Couldn't write to the Spruce data folder, so cleaning didn't start. Check the disk space and the folder's permissions."},
		{"settingsCorrupt", nil, "设置文件已损坏，原文件已另存。排除的文件夹已清空，请重新添加。", "The settings file was damaged, and the original was saved as a separate file. The excluded folders were cleared; add them again."},
		{"notRecorded", nil, "这次操作没有写入历史", "This action wasn't recorded in the history"},
		{"trashNeedsAccess", nil, "需要为 Spruce 开启「完全磁盘访问权限」才能读取" + zhTrash, "Spruce needs Full Disk Access to read the " + enTrash},
		{"appMoved", msg.Args{"app": "Foo"}, "已将「Foo」移到" + zhTrash, "Moved “Foo” to the " + enTrash},
		{"appFilesMoved", msg.Args{"app": "Foo", "count": 1}, "「Foo」的相关文件：已移到" + zhTrash + " 1 项", "Files related to “Foo”: moved 1 item to the " + enTrash},
		{"appFilesNotMoved", msg.Args{"app": "Foo", "count": 2}, "「Foo」的相关文件：2 项未能处理", "Files related to “Foo”: 2 items couldn't be processed"},
		{"uninstallerStill", msg.Args{"app": "Foo"}, "已运行「Foo」的卸载程序，但它仍在已安装的程序中", "Ran the uninstaller of “Foo”, but it is still among the installed programs"},
		{"uninstallStopped", nil, "卸载在中途停止，其余项目没有改动", "Uninstalling stopped partway; the remaining items weren't changed"},
	} {
		m := msg.New("app."+c.key, c.args)
		if got := Stored(m); got != c.zh {
			t.Errorf("%s %v in Chinese\n got %q\nwant %q", c.key, c.args, got, c.zh)
		}
		if got := Render("en", m); got != c.en {
			t.Errorf("%s %v in English\n got %q\nwant %q", c.key, c.args, got, c.en)
		}
	}
}

// TestAppEnglishIsEnglish: no app message holds Chinese in English, nor an exclamation mark.
func TestAppEnglishIsEnglish(t *testing.T) {
	args := msg.Args{"title": "T", "path": "~/x", "reason": "R", "app": "Foo", "rule": "T", "size": "1 GB", "count": 1, "cleaned": 1, "trashed": 1, "failed": 1}
	for _, key := range slices.Sorted(maps.Keys(writers)) {
		if !strings.HasPrefix(key, "app.") {
			continue
		}
		got := Render("en", msg.New(key, args))
		if got == "" || strings.Contains(got, "!") || strings.ContainsFunc(got, func(r rune) bool { return unicode.Is(unicode.Han, r) }) {
			t.Errorf("%s: %q", key, got)
		}
	}
}
