// Copyright 2025-2026 Andrew O'Shei
// SPDX-License-Identifier: Apache-2.0

//go:build !race

package pdftest

// RaceEnabled reports whether the test binary was built with the race
// detector, which changes how much a program allocates. Tests that hold
// code to an allocation budget skip themselves when it is on.
const RaceEnabled = false
