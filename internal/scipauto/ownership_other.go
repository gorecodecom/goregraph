//go:build !darwin

package scipauto

func ownershipIgnored(string) bool { return false }
