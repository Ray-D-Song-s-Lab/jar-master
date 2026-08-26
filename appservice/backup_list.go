package appservice

const backupListPageSize = 10

func normalizeBackupPageIndex(pageIndex int) int {
	if pageIndex < 1 {
		return 1
	}
	return pageIndex
}
