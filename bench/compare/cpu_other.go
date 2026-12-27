// Copyright 2025-2026 Andrew O'Shei
// SPDX-License-Identifier: Apache-2.0

//go:build !unix

package main

import "time"

// processorTime is not known here; the report shows none.
func processorTime() time.Duration { return 0 }
