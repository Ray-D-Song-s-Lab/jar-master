package appservice

const backupListPageSize = 10

func normalizeBackupPageSize(pageSize int) int {
	if pageSize <= 0 {
		return backupListPageSize
	}
	if pageSize > 100 {
		return 100
	}
	return pageSize
}

func normalizeBackupPageIndex(pageIndex int) int {
	if pageIndex < 1 {
		return 1
	}
	return pageIndex
}
