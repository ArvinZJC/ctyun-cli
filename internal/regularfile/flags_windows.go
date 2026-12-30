/*
 * Copyright (c) 2026 IsArvin.
 * This file is part of ctyun-cli. Please refer to the LICENCE file for licence information.
 */

package regularfile

import "os"

// readFlags selects read access without introducing Unix flags on Windows.
const readFlags = os.O_RDONLY
