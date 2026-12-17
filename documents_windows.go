package main

import "golang.org/x/sys/windows"

// documentsDir returns the user's Documents folder, honoring a redirected
// location, or "" when Windows cannot report it.
func documentsDir() string {
	dir, err := windows.KnownFolderPath(windows.FOLDERID_Documents, windows.KF_FLAG_DONT_VERIFY)
	if err != nil {
		return ""
	}
	return dir
}
