// SPDX-License-Identifier: MIT
// Copyright (c) 2025-2026 eshu-hq

package dispatch

import "fmt"

func summarizeOwnershipResolve(data map[string]any) string {
	if data == nil {
		return ""
	}
	count := intVal(data, "count")
	resolved := intVal(data, "resolved_count")
	ambiguous := intVal(data, "ambiguous_count")
	unresolved := intVal(data, "unresolved_count")
	return fmt.Sprintf("Resolved %d/%d resource(s) (%d ambiguous, %d unresolved).", resolved, count, ambiguous, unresolved)
}
