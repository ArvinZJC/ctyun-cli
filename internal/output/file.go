/*
 * Copyright (c) 2026 IsArvin.
 * This file is part of ctyun-cli. Please refer to the LICENCE file for licence information.
 */

package output

import (
	"io"
	"os"

	"github.com/ArvinZJC/ctyun-cli/internal/diagnostic"
	"github.com/ArvinZJC/ctyun-cli/internal/staging"
)

// closeDownloadFile is the close boundary used to verify failed publication cleanup.
var closeDownloadFile = (*os.File).Close

// checkDownloadDestination allows an absent path or an explicitly replaceable
// regular file. A failed lookup must stop both preparation and publication.
func checkDownloadDestination(path string, overwrite bool) error {
	if info, statErr := os.Lstat(path); statErr == nil {
		if !overwrite || !info.Mode().IsRegular() {
			return diagnostic.New("error.output_exists", path)
		}
	} else if !os.IsNotExist(statErr) {
		return statErr
	}
	return nil
}

// WriteFile publishes a completed sibling temporary file without clobbering by default.
func WriteFile(path string, overwrite bool, write func(io.Writer) error) error {
	if err := checkDownloadDestination(path, overwrite); err != nil {
		return err
	}
	return staging.WithFile(path, ".ctyun-download-", func(temporary staging.File) error {
		if err := write(temporary.File); err != nil {
			return err
		}
		if err := temporary.Sync(); err != nil {
			return err
		}
		if err := closeDownloadFile(temporary.File); err != nil {
			return err
		}
		if overwrite {
			if err := checkDownloadDestination(path, true); err != nil {
				return err
			}
		}
		if !temporary.Current() {
			return diagnostic.New("error.download_changed", path)
		}
		if overwrite {
			return os.Rename(temporary.Name(), path)
		}
		return os.Link(temporary.Name(), path)
	})
}
