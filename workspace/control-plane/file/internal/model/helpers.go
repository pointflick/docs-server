// Shared validation and key helpers for model records (kinds, actions,
// scopes, workload/command keys). Keeps wire-value checks in one place.
package model

import "strconv"

// IsValidKind reports whether kind is one of the registered workload kinds.
func IsValidKind(kind string) bool {
	switch kind {
	case KindRing, KindRx, KindEdge, KindDevice:
		return true
	default:
		return false
	}
}

// KindsValid reports whether every kind in kinds is a valid workload kind.
func KindsValid(kinds []string) bool {
	for _, k := range kinds {
		if !IsValidKind(k) {
			return false
		}
	}
	return true
}

// KindAllowed reports whether an enrollment device may authorize kind.
// A nil kinds list means unrestricted; an empty non-nil list allows none.
func KindAllowed(deviceKinds []string, kind string) bool {
	if deviceKinds == nil {
		return true
	}
	for _, k := range deviceKinds {
		if k == kind {
			return true
		}
	}
	return false
}

// IsValidAction reports whether action is in the v0 action-byte set.
func IsValidAction(action int) bool { return ValidActions[action] }

// ScopeMask converts scope names to the lease scope bitmask.
func ScopeMask(scopes []string) uint16 {
	var bits uint16
	for _, s := range scopes {
		bits |= ScopeBits[s]
	}
	return bits
}

// HasScope reports whether the lease scope bitmask includes scope.
func HasScope(bits uint16, scope string) bool {
	return bits&ScopeBits[scope] != 0
}

// WorkloadKey is the registry key for a workload kind/id pair.
func WorkloadKey(kind string, id int) string {
	return kind + "/" + strconv.Itoa(id)
}

// CommandKey is the exactly-once command result key (session, seq).
func CommandKey(sessionID string, seq int) string {
	return sessionID + "|" + strconv.Itoa(seq)
}
