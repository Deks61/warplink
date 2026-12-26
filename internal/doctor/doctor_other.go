//go:build !windows

package doctor

import "fmt"

func findZapretRoots() []string { return nil }

func checkFirewall(_ Environment) CheckItem {
	return CheckItem{
		ID:     "firewall",
		Title:  "Брандмауэр Windows",
		Status: StatusOK,
		Detail: "Неприменимо на этой ОС.",
	}
}

func fixFirewall(_ Environment) error {
	return fmt.Errorf("не поддерживается на этой ОС")
}

func checkApolloService(_ Environment) CheckItem {
	return CheckItem{
		ID:     "apollo_service",
		Title:  "Фоновая служба Apollo",
		Status: StatusOK,
		Detail: "Неприменимо на этой ОС.",
	}
}

func fixApolloService(_ Environment) error {
	return fmt.Errorf("не поддерживается на этой ОС")
}
