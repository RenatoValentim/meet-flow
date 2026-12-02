package postgres

import "slices"

func missingVersions(available, applied []string) []string {
	var missing []string
	for _, version := range available {
		if !slices.Contains(applied, version) {
			missing = append(missing, version)
		}
	}
	return missing
}
