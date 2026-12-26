//go:build !windows

package engine

func AssignPIDToJob(_ int) error          { return nil }
func CloseProcessJob()                    {}
func KillOrphanWarpLinkApollo(_ string)   {}
