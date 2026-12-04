package routeros

import (
	"fmt"
	"strconv"
	"strings"
)

func parseRouterOSVersion(ros string) (version uint64, err error) {
	parts := strings.Split(strings.TrimSpace(ros), ".")
	if len(parts) > 3 {
		return 0, fmt.Errorf("RouterOS version must have at most three parts: %q", ros)
	}
	for i, p := range parts {
		u, parseErr := strconv.ParseUint(p, 10, 8)
		if parseErr != nil {
			return 0, fmt.Errorf("RouterOS version parts parsing error: %w", parseErr)
		}
		version |= u << ((2 - i) * 8)
	}

	if version == 0 {
		err = fmt.Errorf("RouterOS version parsing error, version is zero")
	}
	return
}

func routerOSVersionAtLeast(minVersion string) (bool, error) {
	if RouterOSVersion == "" {
		return false, fmt.Errorf("RouterOS version is not set")
	}

	currentVersion, err := parseRouterOSVersion(RouterOSVersion)
	if err != nil {
		return false, err
	}

	minimumVersion, err := parseRouterOSVersion(minVersion)
	if err != nil {
		return false, err
	}

	return currentVersion >= minimumVersion, nil
}
